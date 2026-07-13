import os
import sys
import subprocess

def reveal_in_explorer(path):
    path = os.path.abspath(path)
    if not os.path.exists(path):
        return
    if os.name == 'nt':
        subprocess.run(['explorer', '/select,', path])
    elif sys.platform == 'darwin':
        subprocess.run(['open', '-R', path])
    else:
        subprocess.run(['xdg-open', os.path.dirname(path)])

def open_folder(path):
    path = os.path.abspath(path)
    if not os.path.exists(path):
        return
    if os.name == 'nt':
        os.startfile(path)
    elif sys.platform == 'darwin':
        subprocess.run(['open', path])
    else:
        subprocess.run(['xdg-open', path])