cmake_minimum_required(VERSION 3.24)
project(NextBoxUi VERSION 3.0.0 LANGUAGES C CXX RC)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

find_package(Qt6 6.8 REQUIRED COMPONENTS Quick QuickControls2 Svg)
qt_standard_project_setup(REQUIRES 6.8)

# The interface is runtime/NextBoxUi.exe, with Qt beside it; NextBox.exe
# (launcher/) starts it from there. See launcher/launcher.c.
qt_add_executable(NextBoxUi WIN32
    app/main.cpp
    app/appinfo.h app/appinfo.cpp
    app/nodemodel.h app/nodemodel.cpp
    app/windowframe.h app/windowframe.cpp
    app/trayicon.h app/trayicon.cpp
    app/coreclient.h app/coreclient.cpp
    app/perfrecorder.h app/perfrecorder.cpp
)

set_source_files_properties(
    qml/Theme.qml qml/Motion.qml qml/Mock.qml qml/Session.qml qml/Api.qml qml/I18n.qml
    PROPERTIES QT_QML_SINGLETON_TYPE TRUE
)

file(GLOB NEXTBOX_FLAGS RELATIVE ${CMAKE_CURRENT_SOURCE_DIR} CONFIGURE_DEPENDS assets/flags/*.svg)

qt_add_qml_module(NextBoxUi
    URI NextBox
    VERSION 1.0
    RESOURCE_PREFIX /qt/qml
    QML_FILES
        qml/Main.qml
        qml/Theme.qml
        qml/Motion.qml
        qml/Mock.qml
        qml/Session.qml
        qml/Api.qml
        qml/I18n.qml
        qml/Strings.js
        qml/SearchIndex.js
        qml/Icons.js
        qml/Format.js
        qml/Palette.js
        qml/Data.js
        qml/Places.js
        qml/Labels.js
        qml/controls/NextboxText.qml
        qml/controls/NextboxIcon.qml
        qml/controls/NextboxCard.qml
        qml/controls/NextboxButton.qml
        qml/controls/NextboxSwitch.qml
        qml/controls/NextboxSegmented.qml
        qml/controls/NextboxBadge.qml
        qml/controls/NextboxChoice.qml
        qml/controls/NextboxTaskStrip.qml
        qml/controls/NextboxFlag.qml
        qml/controls/NextboxSparkline.qml
        qml/controls/NextboxRing.qml
        qml/controls/NextboxPressable.qml
        qml/controls/NextboxToasts.qml
        qml/controls/NextboxTextField.qml
        qml/controls/NextboxTextArea.qml
        qml/controls/NextboxMenu.qml
        qml/controls/NextboxSelect.qml
        qml/controls/NextboxDialog.qml
        qml/controls/NextboxSettingRow.qml
        qml/controls/NextboxScroll.qml
        qml/controls/NextboxSlider.qml
        qml/controls/NextboxGlass.qml
        qml/shell/TitleBar.qml
        qml/shell/PageStack.qml
        qml/shell/DebugOverlay.qml
        qml/shell/TrayPopup.qml
        qml/shell/LockScreen.qml
        qml/shell/UpdateDialog.qml
        qml/shell/SkippedDialog.qml
        qml/pages/HomePage.qml
        qml/pages/HomeSide.qml
        qml/pages/ExitCard.qml
        qml/pages/RouteCard.qml
        qml/pages/NodesPage.qml
        qml/pages/ConnectionsPage.qml
        qml/pages/LogsPage.qml
        qml/pages/SettingsPage.qml
        qml/pages/PolicyPanel.qml
        qml/pages/NodeEditor.qml
        qml/pages/ChainEditor.qml
        qml/pages/SubscriptionDialog.qml
        qml/pages/DupDialog.qml
        qml/pages/settings/HotkeySection.qml
        qml/pages/settings/TraySection.qml
        qml/pages/settings/SecuritySection.qml
        qml/pages/settings/WebdavSection.qml
        qml/pages/settings/DiagSection.qml
        qml/pages/settings/KeySwitch.qml
        qml/pages/settings/AccentPicker.qml
        qml/pages/settings/ColorPanel.qml
        qml/pages/settings/KeySelect.qml
        qml/pages/settings/KeyField.qml
        qml/pages/settings/KeyArea.qml
        qml/pages/settings/AutoStartRow.qml
        qml/pages/settings/GeneralSection.qml
        qml/pages/settings/AppearanceSection.qml
        qml/pages/settings/InboundSection.qml
        qml/pages/settings/TunSection.qml
        qml/pages/settings/RouteSection.qml
        qml/pages/settings/ProcessPicker.qml
        qml/pages/settings/PolicySection.qml
        qml/pages/settings/DnsSection.qml
        qml/pages/settings/TestSection.qml
        qml/pages/settings/BackupSection.qml
        qml/pages/settings/LogSection.qml
        qml/pages/settings/AboutSection.qml
        qml/pages/PlaceholderPage.qml
    RESOURCES
        assets/paw.svg
        launcher/icon.ico
        ${NEXTBOX_FLAGS}
)

target_include_directories(NextBoxUi PRIVATE app)
target_link_libraries(NextBoxUi PRIVATE Qt6::Quick Qt6::QuickControls2 Qt6::Svg dwmapi psapi dxgi comdlg32)

# one Controls style only: the others are not deployed
target_compile_definitions(NextBoxUi PRIVATE NEXTBOX_VERSION="${PROJECT_VERSION}-beta.1")

# Release builds carry no symbol table: the program is about a third the size
if(CMAKE_BUILD_TYPE STREQUAL "Release")
    target_link_options(NextBoxUi PRIVATE -s)
endif()

set_target_properties(NextBoxUi PROPERTIES RUNTIME_OUTPUT_DIRECTORY "${CMAKE_BINARY_DIR}/runtime")

# the launcher: plain C, linked statically, so that it needs nothing beside it
add_executable(NextBox WIN32 launcher/launcher.c launcher/launcher.rc)
target_link_options(NextBox PRIVATE -static -municode -s)
add_dependencies(NextBox NextBoxUi)
# no Qt code in it (and the resource compiler cannot take the generated include path, which has spaces)
set_target_properties(NextBox PROPERTIES AUTOMOC OFF AUTOUIC OFF AUTORCC OFF)
