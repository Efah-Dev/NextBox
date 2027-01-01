cmake_minimum_required(VERSION 3.24)
project(NextBoxUi VERSION 3.1.1 LANGUAGES C CXX RC)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

find_package(Qt6 6.8 REQUIRED COMPONENTS Quick QuickControls2 Svg)
qt_standard_project_setup(REQUIRES 6.8)

# The interface is runtime/NextBoxUi.exe, with Qt beside it; NextBox.exe (the
# core process, cmd/nextbox-core) starts it from there.
qt_add_executable(NextBoxUi WIN32
    app/main.cpp
    app/appinfo.h app/appinfo.cpp
    app/nodemodel.h app/nodemodel.cpp
    app/windowframe.h app/windowframe.cpp
    app/windowplace.h app/windowplace.cpp
    app/trayicon.h app/trayicon.cpp
    app/coreclient.h app/coreclient.cpp
    app/perfrecorder.h app/perfrecorder.cpp
)

# Its icon in Explorer and Task Manager (app/icon.rc: the icon alone). Compiled
# by a command of its own, from the file's folder and by its bare name: given
# to the compiler as a source, windres is handed the target's include folders
# and passes them on to the preprocessor unquoted, which fails as soon as the
# project lies in a folder with a space in its name.
add_custom_command(
    OUTPUT "${CMAKE_CURRENT_BINARY_DIR}/icon.rc.o"
    COMMAND "${CMAKE_RC_COMPILER}" -O coff -i icon.rc -o "${CMAKE_CURRENT_BINARY_DIR}/icon.rc.o"
    WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}/app"
    DEPENDS app/icon.rc assets/icon.ico
    VERBATIM
)
set_source_files_properties("${CMAKE_CURRENT_BINARY_DIR}/icon.rc.o" PROPERTIES EXTERNAL_OBJECT TRUE GENERATED TRUE)
target_sources(NextBoxUi PRIVATE "${CMAKE_CURRENT_BINARY_DIR}/icon.rc.o")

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
        qml/Search.js
        qml/RuleSets.js
        qml/Labels.js
        qml/Keyed.js
        qml/LogLines.js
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
        qml/controls/NextboxPressable.qml
        qml/controls/NextboxToasts.qml
        qml/controls/NextboxTextField.qml
        qml/controls/NextboxTextArea.qml
        qml/controls/NextboxMenu.qml
        qml/controls/NextboxSelect.qml
        qml/controls/NextboxDialog.qml
        qml/controls/NextboxDashes.qml
        qml/controls/NextboxSettingRow.qml
        qml/controls/NextboxScroll.qml
        qml/controls/NextboxScrollBar.qml
        qml/controls/NextboxSlider.qml
        qml/controls/NextboxGlass.qml
        qml/controls/NextboxTip.qml
        qml/controls/NextboxTint.qml
        qml/controls/NextboxTick.qml
        qml/controls/NextboxReveal.qml
        qml/controls/NextboxSwapText.qml
        qml/controls/NextboxListMotion.qml
        qml/shell/TitleBar.qml
        qml/shell/PageStack.qml
        qml/shell/DebugOverlay.qml
        qml/shell/TrayPopup.qml
        qml/shell/LockScreen.qml
        qml/shell/UpdateDialog.qml
        qml/shell/ReportDialog.qml
        qml/shell/StallDialog.qml
        qml/shell/SkippedDialog.qml
        qml/shell/PrivacyDialog.qml
        qml/shell/DedupedDialog.qml
        qml/pages/HomePage.qml
        qml/pages/HomeSide.qml
        qml/pages/ExitCard.qml
        qml/pages/RouteCard.qml
        qml/pages/NodesPage.qml
        qml/pages/ConnectionsPage.qml
        qml/pages/LogsPage.qml
        qml/pages/RoutePage.qml
        qml/pages/RouteSection.qml
        qml/pages/SettingsPage.qml
        qml/pages/PolicyPanel.qml
        qml/pages/NodeEditor.qml
        qml/pages/ChainEditor.qml
        qml/pages/SubscriptionDialog.qml
        qml/pages/NodePickDialog.qml
        qml/pages/ThroughRows.qml
        qml/pages/UaField.qml
        qml/pages/DupDialog.qml
        qml/pages/settings/HotkeySection.qml
        qml/pages/settings/TraySection.qml
        qml/pages/settings/SecuritySection.qml
        qml/pages/settings/WebdavSection.qml
        qml/pages/settings/DiagSection.qml
        qml/pages/settings/BackupAllSection.qml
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
        qml/pages/settings/TunExcludeBox.qml
        qml/pages/settings/ProcessPicker.qml
        qml/pages/settings/RuleSetPicker.qml
        qml/pages/settings/RuleSetField.qml
        qml/pages/settings/DnsSection.qml
        qml/pages/settings/DnsEditDialog.qml
        qml/pages/settings/SubSection.qml
        qml/pages/settings/TestSection.qml
        qml/pages/settings/BackupSection.qml
        qml/pages/settings/LogSection.qml
        qml/pages/settings/AboutSection.qml
    RESOURCES
        assets/paw.svg
        assets/icon.ico
        ${NEXTBOX_FLAGS}
)

target_include_directories(NextBoxUi PRIVATE app)
target_link_libraries(NextBoxUi PRIVATE Qt6::Quick Qt6::QuickControls2 Qt6::Svg dwmapi psapi dxgi comdlg32)

# one Controls style only: the others are not deployed
target_compile_definitions(NextBoxUi PRIVATE NEXTBOX_VERSION="${PROJECT_VERSION}")

# Release builds carry no symbol table: the program is about a third the size
if(CMAKE_BUILD_TYPE STREQUAL "Release")
    target_link_options(NextBoxUi PRIVATE -s)
endif()

set_target_properties(NextBoxUi PROPERTIES RUNTIME_OUTPUT_DIRECTORY "${CMAKE_BINARY_DIR}/runtime")

