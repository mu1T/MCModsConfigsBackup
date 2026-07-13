import os
import json
import re
import zipfile
import base64
from concurrent.futures import ThreadPoolExecutor
from utils.image import shrink_image_bytes

def is_placeholder_version(ver):
    if not ver:
        return True
    ver_clean = ver.strip()
    if ver_clean.startswith("${") and ver_clean.endswith("}"):
        return True
    if ver_clean.startswith("@") and ver_clean.endswith("@"):
        return True
    if "version" in ver_clean.lower() and ("$" in ver_clean or "{" in ver_clean):
        return True
    return False

def extract_version_from_filename(filename):
    name, _ = os.path.splitext(filename)
    clean = re.sub(r'(?i)\b(mc)?1\.\d+(\.\d+)?(-fabric|-forge|-neoforge)?\b', '', name)
    clean = re.sub(r'(?i)\b(fabric|forge|neoforge)\b', '', clean)
    match = re.search(r'[-_](v)?(\d+\.\d+(\.\d+)*(-[a-zA-Z0-9.]+)?)$', clean)
    if match:
        return match.group(2)
    match_any = re.search(r'(\d+\.\d+\.\d+([-a-zA-Z0-9.]+)?|\d+\.\d+([-a-zA-Z0-9.]+)?)', clean)
    if match_any:
        return match_any.group(1)
    return ""

def parse_mod_jar(jar_path):
    meta = {
        "id": "", "name": "", "version": "", "icon_bytes": None,
        "jar_name": os.path.basename(jar_path), "jar_path": jar_path
    }
    try:
        with zipfile.ZipFile(jar_path, 'r') as z:
            nl = z.namelist()
            nl_set = set(nl)
            if "fabric.mod.json" in nl_set:
                with z.open("fabric.mod.json") as f:
                    data = json.loads(f.read().decode('utf-8', errors='ignore'))
                    meta["id"] = data.get("id", "")
                    meta["name"] = data.get("name", meta["id"])
                    meta["version"] = data.get("version", "")
                    icon_path = data.get("icon")
                    if icon_path:
                        if isinstance(icon_path, dict):
                            icon_path = list(icon_path.values())[0]
                        if icon_path in nl_set:
                            meta["icon_bytes"] = z.read(icon_path)
            elif "META-INF/mods.toml" in nl_set or "META-INF/neoforge.mods.toml" in nl_set:
                toml_file = "META-INF/mods.toml" if "META-INF/mods.toml" in nl_set else "META-INF/neoforge.mods.toml"
                with z.open(toml_file) as f:
                    content = f.read().decode('utf-8', errors='ignore')
                    id_m = re.search(r'(?i)\bmodId\s*=\s*["\']([^"\']+)["\']', content)
                    name_m = re.search(r'(?i)\bdisplayName\s*=\s*["\']([^"\']+)["\']', content)
                    ver_m = re.search(r'(?i)\bversion\s*=\s*["\']([^"\']+)["\']', content)
                    logo_m = re.search(r'(?i)\blogoFile\s*=\s*["\']([^"\']+)["\']', content)
                    meta["id"] = id_m.group(1) if id_m else ""
                    meta["name"] = name_m.group(1) if name_m else meta["id"]
                    meta["version"] = ver_m.group(1) if ver_m else ""
                    logo = logo_m.group(1) if logo_m else ""
                    if logo:
                        if logo in nl_set:
                            meta["icon_bytes"] = z.read(logo)
                        else:
                            for name in nl:
                                if name.endswith(logo):
                                    meta["icon_bytes"] = z.read(name)
                                    break
            elif "mcmod.info" in nl_set:
                with z.open("mcmod.info") as f:
                    try:
                        raw = f.read().decode('utf-8', errors='ignore').strip()
                        data = json.loads(raw)
                        if isinstance(data, list) and len(data) > 0:
                            data = data[0]
                        elif isinstance(data, dict) and "modList" in data:
                            data = data["modList"][0]
                        meta["id"] = data.get("modid", "")
                        meta["name"] = data.get("name", meta["id"])
                        meta["version"] = data.get("version", "")
                        logo = data.get("logoFile", "")
                        if logo and logo in nl_set:
                            meta["icon_bytes"] = z.read(logo)
                    except:
                        pass
            if is_placeholder_version(meta["version"]):
                if "META-INF/MANIFEST.MF" in nl_set:
                    try:
                        with z.open("META-INF/MANIFEST.MF") as f:
                            manifest_content = f.read().decode('utf-8', errors='ignore')
                            impl_ver = re.search(r'(?i)Implementation-Version:\s*([^\r\n]+)', manifest_content)
                            spec_ver = re.search(r'(?i)Specification-Version:\s*([^\r\n]+)', manifest_content)
                            if impl_ver:
                                meta["version"] = impl_ver.group(1).strip()
                            elif spec_ver:
                                meta["version"] = spec_ver.group(1).strip()
                    except:
                        pass
                if is_placeholder_version(meta["version"]):
                    meta["version"] = extract_version_from_filename(meta["jar_name"])
        if not meta["id"]:
            clean_name = os.path.splitext(os.path.basename(jar_path))[0]
            clean_name = re.sub(r'[-_]\d+\.\d+.*$', '', clean_name)
            meta["id"] = clean_name.lower()
            meta["name"] = clean_name
        if not meta["icon_bytes"]:
            for name in nl:
                if "icon.png" in name.lower() or "logo.png" in name.lower():
                    try:
                        meta["icon_bytes"] = z.read(name)
                        break
                    except:
                        pass
    except:
        pass
    return meta

def find_configs_for_mod(config_dir, mod_id, mod_name):
    configs = []
    if not os.path.exists(config_dir):
        return configs
    search_terms = {mod_id.lower()}
    if mod_name:
        name_lower = mod_name.lower()
        search_terms.add(name_lower)
        search_terms.add(name_lower.replace(" ", ""))
        search_terms.add(name_lower.replace("-", ""))
        search_terms.add(name_lower.replace("_", ""))
    search_terms.add(mod_id.lower().replace("-", "").replace("_", ""))
    try:
        for item in os.listdir(config_dir):
            item_lower = item.lower()
            matched = False
            for term in search_terms:
                if len(term) < 3:
                    continue
                if (item_lower == term or 
                    item_lower.startswith(term + ".") or 
                    item_lower.startswith(term + "-") or 
                    item_lower == term + "client.toml" or 
                    item_lower == term + "-client.toml" or
                    (os.path.isdir(os.path.join(config_dir, item)) and item_lower == term)):
                    matched = True
                    break
            if matched:
                configs.append(item)
    except:
        pass
    return configs

def scan_all_mods(mc_path, selected_version):
    version_dir = os.path.join(mc_path, "versions", selected_version)
    mods_dir = os.path.join(version_dir, "mods")
    if not os.path.exists(mods_dir) or not any(f.endswith('.jar') for f in os.listdir(mods_dir)):
        mods_dir = os.path.join(mc_path, "mods")
    config_dir = os.path.join(version_dir, "config")
    if not os.path.exists(config_dir):
        config_dir = os.path.join(mc_path, "config")
    if not os.path.exists(mods_dir):
        return {"error": "No mods found"}
    jar_files = [os.path.join(mods_dir, f) for f in os.listdir(mods_dir) if f.endswith('.jar')]
    parsed_metas = []
    with ThreadPoolExecutor(max_workers=os.cpu_count() or 4) as executor:
        parsed_metas = list(executor.map(parse_mod_jar, jar_files))
    mods_data = []
    for meta in parsed_metas:
        matched_configs = find_configs_for_mod(config_dir, meta["id"], meta["name"])
        
        mod_id_l = meta["id"].lower()
        mod_name_l = meta["name"].lower()
        jar_name_l = meta["jar_name"].lower()

        is_minimap = any("xaero" in s and ("minimap" in s or "waypoint" in s) for s in [mod_id_l, mod_name_l, jar_name_l])
        is_worldmap = any("xaero" in s and ("worldmap" in s or "world_map" in s or "world-map" in s or "map" in s) for s in [mod_id_l, mod_name_l, jar_name_l])
        is_voxy = any("voxy" in s for s in [mod_id_l, mod_name_l, jar_name_l])
        is_dh = any("distant" in s and "horizon" in s for s in [mod_id_l, mod_name_l, jar_name_l])

        if meta["id"].lower() == "litematica":
            v_schematics = os.path.join(version_dir, "schematics")
            g_schematics = os.path.join(mc_path, "schematics")
            if os.path.exists(v_schematics):
                matched_configs.append("../schematics")
            elif os.path.exists(g_schematics):
                matched_configs.append("../../schematics")
                
        if is_minimap or is_worldmap:
            for xaero_folder in ["XaeroWaypoints", "XaeroWorldMap", "xaerowaypoints", "xaeroworldmap", "xaero"]:
                v_folder = os.path.join(version_dir, xaero_folder)
                g_folder = os.path.join(mc_path, xaero_folder)
                if os.path.exists(v_folder):
                    matched_configs.append(f"../{xaero_folder}")
                elif os.path.exists(g_folder):
                    matched_configs.append(f"../../{xaero_folder}")

        if is_voxy:
            for voxy_folder in ["voxy", ".voxy"]:
                v_voxy = os.path.join(version_dir, voxy_folder)
                g_voxy = os.path.join(mc_path, voxy_folder)
                if os.path.exists(v_voxy):
                    matched_configs.append(f"../{voxy_folder}")
                elif os.path.exists(g_voxy):
                    matched_configs.append(f"../../{voxy_folder}")

        if is_dh:
            for dh_folder in ["Distant_Horizons_server_data", "Distant_Horizons", "DistantHorizons", "distanthorizons"]:
                v_dh = os.path.join(version_dir, dh_folder)
                g_dh = os.path.join(mc_path, dh_folder)
                if os.path.exists(v_dh):
                    matched_configs.append(f"../{dh_folder}")
                elif os.path.exists(g_dh):
                    matched_configs.append(f"../../{dh_folder}")

        icon_b64 = ""
        if meta["icon_bytes"]:
            shrunk_bytes = shrink_image_bytes(meta["icon_bytes"])
            if shrunk_bytes:
                icon_b64 = base64.b64encode(shrunk_bytes).decode('utf-8')
            meta["icon_bytes"] = None
        mods_data.append({
            "id": meta["id"],
            "name": meta["name"],
            "version": meta["version"],
            "jar_name": meta["jar_name"],
            "jar_path": meta["jar_path"],
            "configs": matched_configs,
            "config_dir": config_dir,
            "icon": icon_b64
        })
    return {"mods": mods_data, "config_dir": config_dir}