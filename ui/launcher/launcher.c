// NextBox.exe: starts the interface, which lives in the "runtime" folder
// beside it (NextBoxUi.exe with Qt's libraries, plugins and QML modules).
// Windows looks for a program's libraries next to the program itself, so
// keeping them out of NextBox's own folder takes a program of their own
// there; this one passes its command line on, waits, and returns the
// interface's exit code (the updater watches it).
#include <windows.h>

int WINAPI wWinMain(HINSTANCE instance, HINSTANCE previous, PWSTR args, int show)
{
    (void)instance; (void)previous; (void)show;
    static wchar_t exe[32768], cmd[65536];
    DWORD n = GetModuleFileNameW(NULL, exe, 32768);
    while (n > 0 && exe[n - 1] != L'\\')
        n--;
    exe[n] = 0;
    lstrcatW(exe, L"runtime\\NextBoxUi.exe");
    lstrcpyW(cmd, L"\"");
    lstrcatW(cmd, exe);
    lstrcatW(cmd, L"\" ");
    if (lstrlenW(args) < 32000)
        lstrcatW(cmd, args);

    // No job object ties the interface to this program: the core, which the
    // interface starts, would be in it too and must outlive both.
    STARTUPINFOW si;
    PROCESS_INFORMATION pi;
    ZeroMemory(&si, sizeof(si));
    si.cb = sizeof(si);
    if (!CreateProcessW(exe, cmd, NULL, NULL, FALSE, 0, NULL, NULL, &si, &pi)) {
        MessageBoxW(NULL, L"NextBox 的界面文件缺失或无法启动（runtime\\NextBoxUi.exe）。请重新解压完整的安装包。\n\nThe interface of NextBox is missing or cannot be started (runtime\\NextBoxUi.exe). Extract the complete package again.",
                    L"NextBox", MB_ICONERROR);
        return 1;
    }
    CloseHandle(pi.hThread);
    WaitForSingleObject(pi.hProcess, INFINITE);
    DWORD code = 1;
    GetExitCodeProcess(pi.hProcess, &code);
    CloseHandle(pi.hProcess);
    return (int)code;
}
