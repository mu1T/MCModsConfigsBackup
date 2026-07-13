import os
import sys
import ctypes
import webview
from bridge import ApiBridge

def enable_dpi_awareness():
    if sys.platform == 'win32':
        try:
            ctypes.windll.shcore.SetProcessDpiAwareness(2)
        except Exception:
            try:
                ctypes.windll.user32.SetProcessDPIAware()
            except Exception:
                pass

def set_windows_icon():
    if sys.platform == 'win32':
        try:
            icon_path = os.path.abspath(os.path.join("img", "ico.ico"))
            if os.path.exists(icon_path):
                user32 = ctypes.windll.user32
                hWnd = user32.GetForegroundWindow()
                ICON_SMALL = 0
                ICON_BIG = 1
                WM_SETICON = 0x0080
                hIcon = user32.LoadImageW(None, icon_path, 1, 0, 0, 0x00000010)
                user32.SendMessageW(hWnd, WM_SETICON, ICON_SMALL, hIcon)
                user32.SendMessageW(hWnd, WM_SETICON, ICON_BIG, hIcon)
        except Exception:
            pass

def main():
    enable_dpi_awareness()
    api = ApiBridge()
    gui_path = os.path.join("gui", "index.html")
    window = webview.create_window(
        title="Minecraft 模组配置备份与恢复工具",
        url=gui_path,
        js_api=api,
        width=1050,
        height=720,
        resizable=True,
        min_size=(900, 600)
    )
    api._window = window
    icon_path = os.path.join("img", "ico.ico")
    webview.start(set_windows_icon, icon=icon_path)

if __name__ == "__main__":
    main()