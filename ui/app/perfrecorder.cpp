#include "perfrecorder.h"

#include <QDateTime>
#include <QDesktopServices>
#include <QDir>
#include <QFile>
#include <QGuiApplication>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QQuickWindow>
#include <QSGRendererInterface>
#include <QScreen>
#include <QSettings>
#include <QUrl>
#include <algorithm>
#include <cmath>

#include <windows.h>
#include <dwmapi.h>
#include <dxgi.h>

using namespace Qt::StringLiterals;

namespace {
const int kMaxFrames = 120000; // more than three minutes at 600 Hz

QString optionsFile(const QString &installDir) { return installDir + u"/config/interface.ini"_s; }

// the keys a user may set, with the values each can take ("" = NextBox's own choice)
const QHash<QString, QStringList> &allowed()
{
    static const QHash<QString, QStringList> a = {
        {u"backend"_s, {u""_s, u"d3d11"_s, u"d3d12"_s, u"vulkan"_s, u"opengl"_s}},
        {u"renderLoop"_s, {u""_s, u"threaded"_s, u"basic"_s}},
        {u"animation"_s, {u""_s, u"elapsed"_s, u"vsync"_s}},
        {u"text"_s, {u""_s, u"native"_s, u"qt"_s, u"curve"_s}},
        {u"alpha"_s, {u""_s, u"off"_s}},
        {u"vsync"_s, {u""_s, u"off"_s}},
    };
    return a;
}

QJsonArray adapters()
{
    QJsonArray out;
    IDXGIFactory1 *factory = nullptr;
    if (FAILED(CreateDXGIFactory1(__uuidof(IDXGIFactory1), reinterpret_cast<void **>(&factory))))
        return out;
    IDXGIAdapter1 *adapter = nullptr;
    for (UINT i = 0; factory->EnumAdapters1(i, &adapter) != DXGI_ERROR_NOT_FOUND; ++i) {
        DXGI_ADAPTER_DESC1 d{};
        adapter->GetDesc1(&d);
        QJsonArray outputs;
        IDXGIOutput *output = nullptr;
        for (UINT j = 0; adapter->EnumOutputs(j, &output) != DXGI_ERROR_NOT_FOUND; ++j) {
            DXGI_OUTPUT_DESC od{};
            output->GetDesc(&od);
            outputs.append(QString::fromWCharArray(od.DeviceName));
            output->Release();
        }
        out.append(QJsonObject{{u"name"_s, QString::fromWCharArray(d.Description)},
                               {u"dedicatedMemoryMB"_s, qint64(d.DedicatedVideoMemory >> 20)},
                               {u"software"_s, bool(d.Flags & DXGI_ADAPTER_FLAG_SOFTWARE)},
                               {u"outputs"_s, outputs}});
        adapter->Release();
    }
    factory->Release();
    return out;
}
}

PerfRecorder *PerfRecorder::instance()
{
    static PerfRecorder *self = new PerfRecorder;
    return self;
}

PerfRecorder *PerfRecorder::create(QQmlEngine *, QJSEngine *)
{
    auto *self = instance();
    QJSEngine::setObjectOwnership(self, QJSEngine::CppOwnership);
    return self;
}

PerfRecorder::PerfRecorder(QObject *parent) : QObject(parent) {}

QVariantMap PerfRecorder::loadOptions(const QString &installDir)
{
    QVariantMap out;
    QSettings file(optionsFile(installDir), QSettings::IniFormat);
    for (auto it = allowed().cbegin(); it != allowed().cend(); ++it) {
        const QString v = file.value(it.key()).toString();
        out.insert(it.key(), it.value().contains(v) ? v : QString());
    }
    return out;
}

void PerfRecorder::setEnvironment(const QString &installDir, const QVariantMap &active)
{
    m_installDir = installDir;
    m_active = active;
    m_options = loadOptions(installDir);
}

void PerfRecorder::setOption(const QString &key, const QString &value)
{
    if (!allowed().contains(key) || !allowed().value(key).contains(value))
        return;
    QDir().mkpath(m_installDir + u"/config"_s);
    QSettings file(optionsFile(m_installDir), QSettings::IniFormat);
    if (value.isEmpty())
        file.remove(key);
    else
        file.setValue(key, value);
    m_options.insert(key, value);
    emit optionsChanged();
}

void PerfRecorder::resetOptions()
{
    QFile::remove(optionsFile(m_installDir));
    m_options = loadOptions(m_installDir);
    emit optionsChanged();
}

void PerfRecorder::attach(QQuickWindow *window)
{
    m_window = window;
    // on the render thread, where these moments happen
    connect(window, &QQuickWindow::beforeSynchronizing, this, [this] { if (m_recording) m_syncAt = m_clock.nsecsElapsed(); }, Qt::DirectConnection);
    connect(window, &QQuickWindow::afterSynchronizing, this, [this] { if (m_recording) m_syncDone = m_clock.nsecsElapsed(); }, Qt::DirectConnection);
    connect(window, &QQuickWindow::beforeRendering, this, [this] { if (m_recording) m_renderAt = m_clock.nsecsElapsed(); }, Qt::DirectConnection);
    connect(window, &QQuickWindow::afterRendering, this, [this] { if (m_recording) m_renderDone = m_clock.nsecsElapsed(); }, Qt::DirectConnection);
    connect(window, &QQuickWindow::frameSwapped, this, [this] {
        if (!m_recording)
            return;
        const qint64 now = m_clock.nsecsElapsed();
        QMutexLocker lock(&m_mutex);
        if (int(m_frames.size()) < kMaxFrames)
            m_frames.push_back({now, float((m_syncDone - m_syncAt) / 1e6), float((m_renderDone - m_renderAt) / 1e6), float((now - m_renderDone) / 1e6)});
    }, Qt::DirectConnection);
    // on the interface thread: the animations have just been stepped
    connect(window, &QQuickWindow::afterAnimating, this, [this] {
        if (!m_recording)
            return;
        QMutexLocker lock(&m_mutex);
        if (int(m_ticks.size()) < kMaxFrames)
            m_ticks.push_back(m_clock.nsecsElapsed());
    });
}

void PerfRecorder::start(const QString &label)
{
    if (m_recording || !m_window)
        return;
    {
        QMutexLocker lock(&m_mutex);
        m_frames.clear();
        m_ticks.clear();
        m_marks.clear();
        m_frames.reserve(8192);
        m_ticks.reserve(8192);
    }
    m_label = label;
    m_clock.start();
    m_recording = true;
    emit recordingChanged();
}

void PerfRecorder::mark(const QString &text)
{
    if (!m_recording)
        return;
    QMutexLocker lock(&m_mutex);
    m_marks.emplace_back(m_clock.nsecsElapsed(), text);
}

QVariantMap PerfRecorder::describe() const
{
    QVariantMap env;
    env.insert(u"nextbox"_s, QStringLiteral(NEXTBOX_VERSION));
    env.insert(u"qt"_s, QString::fromLatin1(qVersion()));
    OSVERSIONINFOEXW v{};
    v.dwOSVersionInfoSize = sizeof(v);
    using Fn = LONG(WINAPI *)(OSVERSIONINFOEXW *);
    if (auto fn = Fn(GetProcAddress(GetModuleHandleW(L"ntdll.dll"), "RtlGetVersion")))
        fn(&v);
    env.insert(u"windowsBuild"_s, int(v.dwBuildNumber));

    QVariantList screens;
    for (const QScreen *s : QGuiApplication::screens()) {
        screens.append(QVariantMap{{u"name"_s, s->name()}, {u"refreshHz"_s, s->refreshRate()}, {u"scale"_s, s->devicePixelRatio()},
                                   {u"width"_s, s->size().width() * s->devicePixelRatio()}, {u"height"_s, s->size().height() * s->devicePixelRatio()},
                                   {u"primary"_s, s == QGuiApplication::primaryScreen()}, {u"hasWindow"_s, m_window && s == m_window->screen()}});
    }
    env.insert(u"screens"_s, screens);
    env.insert(u"adapters"_s, adapters().toVariantList());

    // what the desktop compositor itself says about its timing
    DWM_TIMING_INFO t{};
    t.cbSize = sizeof(t);
    if (SUCCEEDED(DwmGetCompositionTimingInfo(nullptr, &t)) && t.rateRefresh.uiDenominator) {
        LARGE_INTEGER freq;
        QueryPerformanceFrequency(&freq);
        env.insert(u"compositorHz"_s, double(t.rateRefresh.uiNumerator) / t.rateRefresh.uiDenominator);
        env.insert(u"compositorPeriodMs"_s, double(t.qpcRefreshPeriod) * 1000.0 / double(freq.QuadPart));
    }
    if (m_window) {
        static const QHash<int, QString> apis = {{int(QSGRendererInterface::Direct3D11), u"d3d11"_s}, {int(QSGRendererInterface::Direct3D12), u"d3d12"_s},
                                                {int(QSGRendererInterface::Vulkan), u"vulkan"_s}, {int(QSGRendererInterface::OpenGL), u"opengl"_s},
                                                {int(QSGRendererInterface::Software), u"software"_s}};
        env.insert(u"graphicsApi"_s, apis.value(int(m_window->rendererInterface()->graphicsApi()), u"other"_s));
        env.insert(u"windowWidth"_s, m_window->width() * m_window->devicePixelRatio());
        env.insert(u"windowHeight"_s, m_window->height() * m_window->devicePixelRatio());
        env.insert(u"alphaBuffer"_s, m_window->format().alphaBufferSize() > 0);
        env.insert(u"swapInterval"_s, m_window->format().swapInterval());
    }
    env.insert(u"active"_s, m_active);
    QVariantMap vars;
    for (const char *name : {"QSG_RENDER_LOOP", "QSG_RHI_BACKEND", "QSG_USE_SIMPLE_ANIMATION_DRIVER", "QSG_NO_VSYNC", "QT_SCALE_FACTOR", "QSG_ATLAS_WIDTH"})
        if (qEnvironmentVariableIsSet(name))
            vars.insert(QString::fromLatin1(name), qEnvironmentVariable(name));
    env.insert(u"environment"_s, vars);
    return env;
}

// The figures a person reads first: how many frames a second while frames
// were being shown, and how many of them came late.
QVariantMap PerfRecorder::summarise() const
{
    QVariantMap s;
    const double hz = m_window && m_window->screen() ? m_window->screen()->refreshRate() : 60;
    const double period = 1000.0 / (hz > 1 ? hz : 60);
    std::vector<double> gaps;
    gaps.reserve(m_frames.size());
    double busy = 0; // time spent in runs of frames, without the pauses when nothing moved
    int late = 0, veryLate = 0;
    for (size_t i = 1; i < m_frames.size(); ++i) {
        const double gap = double(m_frames[i].shown - m_frames[i - 1].shown) / 1e6;
        if (gap > 100)
            continue; // the scene stood still: not a slow frame
        gaps.push_back(gap);
        busy += gap;
        if (gap > period * 1.5)
            ++late;
        if (gap > period * 2.5)
            ++veryLate;
    }
    s.insert(u"refreshHz"_s, hz);
    s.insert(u"frames"_s, int(m_frames.size()));
    s.insert(u"measured"_s, int(gaps.size()));
    if (gaps.empty())
        return s;
    std::vector<double> sorted = gaps;
    std::sort(sorted.begin(), sorted.end());
    auto pct = [&](double p) { return sorted[std::min(sorted.size() - 1, size_t(sorted.size() * p))]; };
    s.insert(u"fps"_s, gaps.size() * 1000.0 / busy);
    s.insert(u"medianMs"_s, pct(0.5));
    s.insert(u"p95Ms"_s, pct(0.95));
    s.insert(u"p99Ms"_s, pct(0.99));
    s.insert(u"worstMs"_s, sorted.back());
    s.insert(u"late"_s, late);
    s.insert(u"veryLate"_s, veryLate);
    // how the gaps spread, in refreshes: 1 = on time, 2 = one refresh skipped, …
    QVariantList spread;
    int buckets[6] = {};
    for (double g : gaps)
        ++buckets[std::clamp(int(std::lround(g / period)), 0, 5)];
    for (int b : buckets)
        spread.append(b);
    s.insert(u"spread"_s, spread);
    double sync = 0, render = 0, present = 0, syncMax = 0, renderMax = 0, presentMax = 0;
    for (const Frame &f : m_frames) {
        sync += f.sync; render += f.render; present += f.present;
        syncMax = std::max<double>(syncMax, f.sync); renderMax = std::max<double>(renderMax, f.render); presentMax = std::max<double>(presentMax, f.present);
    }
    const double n = double(m_frames.size());
    s.insert(u"syncMs"_s, sync / n); s.insert(u"renderMs"_s, render / n); s.insert(u"presentMs"_s, present / n);
    s.insert(u"syncMaxMs"_s, syncMax); s.insert(u"renderMaxMs"_s, renderMax); s.insert(u"presentMaxMs"_s, presentMax);
    s.insert(u"animationSteps"_s, int(m_ticks.size()));
    return s;
}

QString PerfRecorder::stop()
{
    if (!m_recording)
        return {};
    m_recording = false;
    const qint64 length = m_clock.nsecsElapsed();
    QMutexLocker lock(&m_mutex);
    m_summary = summarise();

    QJsonObject doc;
    doc.insert(u"what"_s, u"NextBox performance recording"_s);
    doc.insert(u"label"_s, m_label);
    doc.insert(u"at"_s, QDateTime::currentDateTime().toString(Qt::ISODate));
    doc.insert(u"lengthMs"_s, double(length) / 1e6);
    doc.insert(u"environment"_s, QJsonObject::fromVariantMap(describe()));
    doc.insert(u"summary"_s, QJsonObject::fromVariantMap(m_summary));
    QJsonArray marks;
    for (const auto &m : m_marks)
        marks.append(QJsonArray{double(m.first) / 1e6, m.second});
    doc.insert(u"marks"_s, marks);
    // one row a frame: [shown at (ms), sync, render, present]; times rounded to 10 µs
    auto r = [](double v) { return std::round(v * 100.0) / 100.0; };
    QJsonArray frames;
    for (const Frame &f : m_frames)
        frames.append(QJsonArray{r(double(f.shown) / 1e6), r(f.sync), r(f.render), r(f.present)});
    doc.insert(u"frames"_s, frames);
    QJsonArray ticks;
    for (qint64 t : m_ticks)
        ticks.append(r(double(t) / 1e6));
    doc.insert(u"animationSteps"_s, ticks);

    const QString dir = m_installDir + u"/config/diagnostics"_s;
    QDir().mkpath(dir);
    m_lastFile = QDir::toNativeSeparators(dir + u"/NextBox-perf-"_s + QDateTime::currentDateTime().toString(u"yyyyMMdd-HHmmss"_s) + u".json"_s);
    QFile f(m_lastFile);
    if (f.open(QIODevice::WriteOnly))
        f.write(QJsonDocument(doc).toJson(QJsonDocument::Compact));
    lock.unlock();
    emit recordingChanged();
    emit finished();
    return m_lastFile;
}

void PerfRecorder::openFolder() const
{
    const QString dir = m_installDir + u"/config/diagnostics"_s;
    QDir().mkpath(dir);
    QDesktopServices::openUrl(QUrl::fromLocalFile(dir));
}
