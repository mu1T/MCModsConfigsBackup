let allMods = [];
let currentFilter = 'all';
let rightClickedMod = null;
let backupTotalFiles = 0;

window.addEventListener('pywebviewready', () => {
    pywebview.api.get_init_paths().then(res => {
        document.getElementById('mc-dir').value = res.mc_dir;
        document.getElementById('backup-dir').value = res.backup_dir;
        if (res.mc_dir) {
            refreshVersions();
        }
    });
});

window.addEventListener('click', (event) => {
    const modal = document.getElementById('settings-modal');
    if (event.target === modal) {
        modal.style.display = 'none';
    }
    const contextMenu = document.getElementById('context-menu');
    if (contextMenu) {
        contextMenu.style.display = 'none';
    }
});

function toggleLoading(show, text = "正在处理中...", showProgress = false) {
    document.getElementById('loading-overlay').style.display = show ? 'flex' : 'none';
    document.getElementById('overlay-text').textContent = text;
    document.getElementById('progress-container').style.display = showProgress ? 'block' : 'none';
    document.getElementById('progress-bar').style.width = '0%';
    document.getElementById('close-overlay-btn').style.display = 'none';
}

function initBackupProgress(total) {
    backupTotalFiles = total;
    toggleLoading(true, "准备打包备份文件...", true);
    document.getElementById('close-overlay-btn').style.display = 'block';
}

function updateBackupProgress(current, filename) {
    let percent = (current / backupTotalFiles) * 100;
    document.getElementById('progress-bar').style.width = percent + '%';
    document.getElementById('overlay-text').textContent = `正在归档 (${current}/${backupTotalFiles}): ${filename}`;
}

function cancelBackupClick() {
    let confirm_cancel = confirm("是否取消备份？这将删除已生成的压缩包并停止备份。");
    if (confirm_cancel) {
        pywebview.api.cancel_backup();
    }
}

function toggleSettingsModal(show) {
    document.getElementById('settings-modal').style.display = show ? 'flex' : 'none';
}

function selectPath(type) {
    const title = type === 'mc_dir' ? '选择 .minecraft 目录' : '选择备份目录';
    pywebview.api.select_folder(title).then(path => {
        if (path) {
            document.getElementById(type === 'mc_dir' ? 'mc-dir' : 'backup-dir').value = path;
            if (type === 'mc_dir') {
                refreshVersions();
            }
        }
    });
}

function refreshVersions() {
    const mcPath = document.getElementById('mc-dir').value;
    pywebview.api.scan_versions(mcPath).then(dirs => {
        const select = document.getElementById('version-select');
        select.innerHTML = '';
        if (dirs.length === 0) {
            select.innerHTML = '<option value="">未找到版本</option>';
            return;
        }
        dirs.forEach(d => {
            const opt = document.createElement('option');
            opt.value = d;
            opt.textContent = d;
            select.appendChild(opt);
        });
    });
}

function onVersionChange() {
    document.getElementById('mod-list').innerHTML = `
        <div class="empty-tips">
            <p>版本已更改，请重新进行扫描</p>
        </div>`;
    allMods = [];
    updateTabCounts();
}

function scanMods() {
    const mcPath = document.getElementById('mc-dir').value;
    const ver = document.getElementById('version-select').value;
    if (!mcPath || !ver) {
        alert("请先设置目录与版本！");
        return;
    }
    toggleLoading(true, "正在分析模组与配置文件...", false);
    pywebview.api.scan_mods_and_configs(mcPath, ver).then(res => {
        toggleLoading(false);
        if (res.error) {
            alert(res.error);
            return;
        }
        allMods = res.mods;
        updateTabCounts();
        renderList();
    });
}

function updateTabCounts() {
    const allCount = allMods.length;
    const hasConfigCount = allMods.filter(m => m.configs && m.configs.length > 0).length;
    document.getElementById('tab-all').textContent = `全部 (${allCount})`;
    document.getElementById('tab-config').textContent = `有配置文件 (${hasConfigCount})`;
}

function setFilterTab(tab) {
    currentFilter = tab;
    document.getElementById('tab-all').classList.toggle('active', tab === 'all');
    document.getElementById('tab-config').classList.toggle('active', tab === 'config');
    renderList();
}

function renderList() {
    const container = document.getElementById('mod-list');
    container.innerHTML = "";
    const searchVal = document.getElementById('search-input').value.toLowerCase();
    if (allMods.length === 0) {
        container.innerHTML = `<div class="empty-tips"><p>暂无数据</p></div>`;
        return;
    }
    let filtered = allMods.filter(m => {
        const matchesSearch = m.id.toLowerCase().includes(searchVal) || m.name.toLowerCase().includes(searchVal);
        const matchesTab = currentFilter === 'all' || (m.configs && m.configs.length > 0);
        return matchesSearch && matchesTab;
    });
    if (filtered.length === 0) {
        container.innerHTML = `<div class="empty-tips"><p>未找到匹配结果</p></div>`;
        return;
    }
    let html = '';
    filtered.forEach(m => {
        const isChecked = m.selected !== undefined ? m.selected : (m.configs && m.configs.length > 0);
        m.selected = isChecked;
        const iconHtml = m.icon 
            ? `<img src="data:image/png;base64,${m.icon}" alt="icon">` 
            : `<span class="fallback-icon">${m.name.charAt(0).toUpperCase()}</span>`;
        const configBadge = m.configs && m.configs.length > 0 
            ? `<span class="badge">已匹配 ${m.configs.length} 项</span>` 
            : '';
        const configText = m.configs && m.configs.length > 0 
            ? `关联配置: ${m.configs.join(', ')}` 
            : '无匹配到的配置文件';
        const configColor = m.configs && m.configs.length > 0 ? 'color: #34d399;' : '';
        html += `
            <div class="mod-row" data-mod-id="${m.id}" oncontextmenu="handleRightClick(event, '${m.id}')">
                <div class="chk-col">
                    <input type="checkbox" class="mod-checkbox" ${isChecked ? 'checked' : ''} onchange="toggleModSelected('${m.id}', this.checked)">
                </div>
                <div class="icon-col">
                    ${iconHtml}
                </div>
                <div class="info-col">
                    <div class="mod-title">${m.name}<span class="mod-ver">${m.version || '未知'}</span>${configBadge}</div>
                    <div class="mod-configs" style="${configColor}">${configText}</div>
                </div>
            </div>
        `;
    });
    container.innerHTML = html;
}

function toggleModSelected(modId, checked) {
    const mod = allMods.find(m => m.id === modId);
    if (mod) mod.selected = checked;
}

function filterList() {
    renderList();
}

function handleRightClick(event, modId) {
    event.preventDefault();
    const mod = allMods.find(m => m.id === modId);
    if (!mod) return;
    rightClickedMod = mod;
    const menu = document.getElementById('context-menu');
    const configsArea = document.getElementById('ctx-configs-area');
    const sep = document.getElementById('ctx-sep');
    configsArea.innerHTML = '';
    if (mod.configs && mod.configs.length > 0) {
        sep.style.display = 'block';
        mod.configs.forEach(cfg => {
            const div = document.createElement('div');
            div.className = 'menu-item';
            div.style.color = '#34d399';
            div.textContent = `查看: config/${cfg.replace('../', '')}`;
            div.onclick = () => ctxOpenConfig(cfg);
            configsArea.appendChild(div);
        });
    } else {
        sep.style.display = 'none';
    }
    const menuWidth = 190;
    const menuHeight = 100 + (mod.configs ? mod.configs.length * 30 : 0);
    let posX = event.clientX;
    let posY = event.clientY;
    if (posX + menuWidth > window.innerWidth) posX = window.innerWidth - menuWidth;
    if (posY + menuHeight > window.innerHeight) posY = window.innerHeight - menuHeight;
    menu.style.left = posX + 'px';
    menu.style.top = posY + 'px';
    menu.style.display = 'block';
}

function ctxLocateJar() {
    if (rightClickedMod) {
        pywebview.api.locate_mod_file(rightClickedMod.jar_path);
    }
}

function ctxOpenConfig(relPath) {
    if (rightClickedMod) {
        pywebview.api.open_mod_config(rightClickedMod.config_dir, relPath);
    }
}

function doBackup() {
    const mcPath = document.getElementById('mc-dir').value;
    const ver = document.getElementById('version-select').value;
    const backupDir = document.getElementById('backup-dir').value;
    const backupCache = document.getElementById('backup-cache-toggle').checked;
    const cpuUltra = document.getElementById('cpu-ultra-toggle').checked;
    const selectedIds = allMods.filter(m => m.selected).map(m => m.id);
    if (selectedIds.length === 0) {
        alert("未选中任何需要备份配置的模组！");
        return;
    }
    toggleLoading(true, "正在分析待打包的配置物理文件...", false);
    pywebview.api.execute_backup(mcPath, ver, selectedIds, backupDir, backupCache, cpuUltra).then(res => {
        toggleLoading(false);
        if (res.error) {
            alert(res.error);
        } else if (res.info === "Cancelled") {
            console.log("Cancelled");
        } else {
            alert(res.success);
        }
    });
}

function doRestore() {
    const mcPath = document.getElementById('mc-dir').value;
    const ver = document.getElementById('version-select').value;
    if (!mcPath || !ver) {
        alert("请确认路径与版本设置！");
        return;
    }
    pywebview.api.prepare_restore(mcPath, ver).then(res => {
        if (res.error) {
            alert(res.error);
            return;
        }
        if (res.info === "Cancelled") {
            return;
        }
        let approved_files = [...res.ready_files];
        if (res.legacy) {
            alert("该备份未包含模组元数据清单，将直接全量覆盖还原。");
        } else {
            if (res.skipped_mods && res.skipped_mods.length > 0) {
                let names = res.skipped_mods.map(m => m.mod_name).join(", ");
                alert("以下模组在目标版本中未安装，其配置文件将被自动跳过：\n" + names);
            }
            if (res.mismatched_mods && res.mismatched_mods.length > 0) {
                let msg = "检测到以下模组版本不一致，是否继续还原它们的配置文件？\n\n";
                res.mismatched_mods.forEach(m => {
                    msg += `- ${m.mod_name} (备份: ${m.backup_ver}, 当前: ${m.target_ver})\n`;
                });
                let confirm_mismatch = confirm(msg);
                if (confirm_mismatch) {
                    res.mismatched_mods.forEach(m => {
                        approved_files.push(m.src_rel);
                    });
                }
            }
        }
        if (approved_files.length === 0) {
            alert("没有可还原的配置文件。");
            return;
        }
        toggleLoading(true, "正在释放覆盖目标配置...", false);
        pywebview.api.commit_restore(mcPath, ver, res.zip_path, approved_files).then(restore_res => {
            toggleLoading(false);
            if (restore_res.error) {
                alert(restore_res.error);
            } else if (restore_res.success) {
                alert(restore_res.success);
                scanMods();
            }
        });
    });
}