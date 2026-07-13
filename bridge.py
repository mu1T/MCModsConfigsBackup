import os
import sys
import json
import zipfile
import gc
import shutil
from datetime import datetime
import webview
from utils.system import reveal_in_explorer, open_folder
from utils.scanner import scan_all_mods

class ApiBridge:
    def __init__(self):
        self._window = None
        self.current_mods_cache = []

    def get_init_paths(self):
        default_mc = os.path.expandvars(r"%APPDATA%\.minecraft")
        if sys.platform == 'darwin':
            default_mc = os.path.expanduser("~/Library/Application Support/minecraft")
        return {
            "mc_dir": default_mc if os.path.exists(default_mc) else "",
            "backup_dir": os.getcwd()
        }

    def select_folder(self, title):
        result = self._window.create_file_dialog(webview.FOLDER_DIALOG)
        return result[0] if result else None

    def scan_versions(self, mc_path):
        versions_dir = os.path.join(mc_path, "versions")
        if not os.path.exists(versions_dir):
            return []
        try:
            dirs = [d for d in os.listdir(versions_dir) if os.path.isdir(os.path.join(versions_dir, d))]
            return sorted(dirs)
        except Exception:
            return []

    def scan_mods_and_configs(self, mc_path, selected_version):
        result = scan_all_mods(mc_path, selected_version)
        if "error" in result:
            return result
        self.current_mods_cache = []
        for m in result["mods"]:
            m_copy = m.copy()
            m_copy.pop("icon", None)
            self.current_mods_cache.append(m_copy)
        gc.collect()
        return result

    def locate_mod_file(self, jar_path):
        reveal_in_explorer(jar_path)

    def open_mod_config(self, config_dir, config_rel_path):
        full_path = os.path.abspath(os.path.join(config_dir, config_rel_path))
        if os.path.isdir(full_path):
            open_folder(full_path)
        else:
            reveal_in_explorer(full_path)

    def execute_backup(self, mc_path, selected_version, selected_ids, backup_dir):
        if not self.current_mods_cache:
            return {"error": "No cache found"}
        selected_mods = [m for m in self.current_mods_cache if m["id"] in selected_ids]
        if not selected_mods:
            return {"error": "No selected mods"}
        if not os.path.exists(backup_dir):
            os.makedirs(backup_dir, exist_ok=True)
        timestamp = datetime.now().strftime("%Y%m%d_%H%M%S")
        zip_name = f"MC_Config_Backup_{selected_version}_{timestamp}.zip"
        zip_path = os.path.join(backup_dir, zip_name)
        try:
            files_count = 0
            added_paths = set()
            with zipfile.ZipFile(zip_path, 'w', zipfile.ZIP_DEFLATED) as zipf:
                meta_log = []
                for meta in selected_mods:
                    config_dir = meta["config_dir"]
                    for rel_p in meta["configs"]:
                        full_path = os.path.abspath(os.path.join(config_dir, rel_p))
                        if os.path.exists(full_path):
                            if rel_p.startswith("../"):
                                archive_name = rel_p.replace("../", "")
                            elif rel_p.startswith("../../"):
                                archive_name = rel_p.replace("../../", "")
                            else:
                                archive_name = os.path.join("config", rel_p)
                            meta_log.append({
                                "mod_id": meta["id"],
                                "mod_name": meta["name"],
                                "version": meta["version"],
                                "src_rel": archive_name
                            })
                            if os.path.isfile(full_path):
                                if archive_name not in added_paths:
                                    zipf.write(full_path, archive_name)
                                    added_paths.add(archive_name)
                                    files_count += 1
                            elif os.path.isdir(full_path):
                                for root_d, _, filenames in os.walk(full_path):
                                    for fname in filenames:
                                        f_file_path = os.path.join(root_d, fname)
                                        r_path = os.path.relpath(f_file_path, os.path.dirname(full_path))
                                        zip_entry_path = os.path.join(archive_name, r_path)
                                        if zip_entry_path not in added_paths:
                                            zipf.write(f_file_path, zip_entry_path)
                                            added_paths.add(zip_entry_path)
                                            files_count += 1
                zipf.writestr("backup_manifest.json", json.dumps(meta_log, indent=4, ensure_ascii=False))
            if files_count == 0:
                if os.path.exists(zip_path):
                    os.remove(zip_path)
                return {"error": "No config files found to backup"}
            return {"success": f"Backup completed: {zip_name}\nPacked {files_count} file(s)."}
        except Exception as e:
            return {"error": str(e)}

    def prepare_restore(self, mc_path, selected_version):
        result = self._window.create_file_dialog(
            webview.OPEN_DIALOG, 
            file_types=('ZIP Files (*.zip)',)
        )
        if not result:
            return {"info": "Cancelled"}
        zip_path = result[0]
        try:
            with zipfile.ZipFile(zip_path, 'r') as zipf:
                nl = zipf.namelist()
                if "backup_manifest.json" not in nl:
                    return {
                        "zip_path": zip_path,
                        "ready_files": [n for n in nl if n != "backup_manifest.json"],
                        "mismatched_mods": [],
                        "skipped_mods": [],
                        "legacy": True
                    }
                with zipf.open("backup_manifest.json") as f:
                    manifest = json.loads(f.read().decode('utf-8', errors='ignore'))
            target_scan = scan_all_mods(mc_path, selected_version)
            if "error" in target_scan:
                return target_scan
            target_mods = {m["id"]: m["version"] for m in target_scan.get("mods", [])}
            ready_files = []
            mismatched_mods = []
            skipped_mods_set = set()
            skipped_mods = []
            for item in manifest:
                mod_id = item["mod_id"]
                mod_name = item["mod_name"]
                backup_ver = item.get("version", "")
                src_rel = item["src_rel"]
                if mod_id not in target_mods:
                    if mod_id not in skipped_mods_set:
                        skipped_mods_set.add(mod_id)
                        skipped_mods.append({"mod_id": mod_id, "mod_name": mod_name})
                    continue
                target_ver = target_mods[mod_id]
                if target_ver == backup_ver:
                    ready_files.append(src_rel)
                else:
                    mismatched_mods.append({
                        "mod_id": mod_id,
                        "mod_name": mod_name,
                        "backup_ver": backup_ver,
                        "target_ver": target_ver,
                        "src_rel": src_rel
                    })
            return {
                "zip_path": zip_path,
                "ready_files": ready_files,
                "mismatched_mods": mismatched_mods,
                "skipped_mods": skipped_mods,
                "legacy": False
            }
        except Exception as e:
            return {"error": str(e)}

    def commit_restore(self, mc_path, selected_version, zip_path, approved_files):
        version_dir = os.path.join(mc_path, "versions", selected_version)
        has_isolated_config = os.path.exists(os.path.join(version_dir, "config"))
        has_isolated_schematics = os.path.exists(os.path.join(version_dir, "schematics"))
        try:
            with zipfile.ZipFile(zip_path, 'r') as zipf:
                for member in zipf.namelist():
                    if member == "backup_manifest.json":
                        continue
                    is_approved = False
                    if member in approved_files:
                        is_approved = True
                    else:
                        for app_file in approved_files:
                            if member.startswith(app_file + "/"):
                                is_approved = True
                                break
                    if not is_approved:
                        continue
                    target_subpath = member
                    if member.startswith("config/"):
                        if has_isolated_config:
                            target_subpath = os.path.join("versions", selected_version, member)
                    elif member.startswith("schematics/"):
                        if has_isolated_schematics:
                            target_subpath = os.path.join("versions", selected_version, member)
                    full_dest_path = os.path.join(mc_path, target_subpath)
                    os.makedirs(os.path.dirname(full_dest_path), exist_ok=True)
                    if not member.endswith('/'):
                        with zipf.open(member) as source, open(full_dest_path, "wb") as target:
                            shutil.copyfileobj(source, target)
            return {"success": "Restored successfully"}
        except Exception as e:
            return {"error": str(e)}