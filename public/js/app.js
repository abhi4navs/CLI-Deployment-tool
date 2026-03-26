document.addEventListener('DOMContentLoaded', () => {
    const els = {
        cfgName: document.getElementById('cfg-name'),
        cfgDesc: document.getElementById('cfg-desc'),
        cfgServers: document.getElementById('cfg-servers'),
        cfgSteps: document.getElementById('cfg-steps'),
        cfgHc: document.getElementById('cfg-hc'),
        statusDot: document.getElementById('status-dot'),
        statusText: document.getElementById('status-text'),
        deployBtn: document.getElementById('deploy-btn'),
        healthBtn: document.getElementById('check-health-btn'),
        healthResults: document.getElementById('health-results'),
        terminal: document.getElementById('terminal')
    };

    let logSource = null;

    // Fetch initial config
    async function loadConfig() {
        try {
            const res = await fetch('/api/config');
            if (!res.ok) throw new Error('Failed to load config');
            const cfg = await res.json();

            // Populate UI
            els.cfgName.textContent = cfg.name;
            els.cfgName.classList.remove('loading');
            
            if (cfg.description) {
                els.cfgDesc.textContent = cfg.description;
            } else {
                els.cfgDesc.textContent = 'No description provided';
            }
            els.cfgDesc.classList.remove('loading');

            const totalSteps = (cfg.pre_deploy?.length || 0) + (cfg.deploy?.length || 0) + (cfg.post_deploy?.length || 0);
            els.cfgSteps.textContent = totalSteps;
            els.cfgSteps.classList.remove('loading');

            els.cfgHc.textContent = cfg.health_check?.enabled ? 'Enabled' : 'Disabled';
            els.cfgHc.classList.remove('loading');

            els.cfgServers.innerHTML = (cfg.servers || []).map(s => `
                <li class="server-item">
                    <div class="server-indicator"></div>
                    ${s.name || s.host} <span style="color:#666">(${s.user}@${s.host})</span>
                </li>
            `).join('');

        } catch (err) {
            console.error(err);
            els.cfgName.textContent = 'Error loading config';
            els.cfgName.classList.remove('loading');
        }
    }

    // Health Check
    async function checkHealth() {
        els.healthBtn.disabled = true;
        els.healthBtn.textContent = 'Checking...';
        els.healthResults.innerHTML = '';
        
        try {
            const res = await fetch('/api/status');
            const data = await res.json();
            
            if (!data.enabled) {
                els.healthResults.innerHTML = '<div class="health-result-item">Health checks not configured.</div>';
            } else {
                const resultsHtml = data.results.map(r => `
                    <div class="health-result-item ${r.Passed ? 'passed' : 'failed'}">
                        <strong>${r.Name}</strong><br/>
                        <span style="color:#aaa; font-size:0.8em">${r.Message}</span>
                    </div>
                `).join('');
                els.healthResults.innerHTML = resultsHtml;
            }
        } catch (err) {
            els.healthResults.innerHTML = '<div class="health-result-item failed">Failed to run health checks. API error.</div>';
        } finally {
            els.healthBtn.disabled = false;
            els.healthBtn.innerHTML = 'Run Health Checks';
        }
    }

    // Start Deploy
    async function startDeploy() {
        try {
            els.deployBtn.disabled = true;
            els.statusDot.className = 'dot running';
            els.statusText.textContent = 'Deployment in progress...';
            els.terminal.innerHTML = '<div class="log-line welcome">Started deployment... Waiting for logs...</div>';

            const res = await fetch('/api/deploy', { method: 'POST' });
            if (!res.ok) {
                const txt = await res.text();
                throw new Error(txt);
            }
            
            // Connect to SSE for logs
            connectLogs();
            
        } catch (err) {
            els.deployBtn.disabled = false;
            els.statusDot.className = 'dot error';
            els.statusText.textContent = 'Failed to start deployment';
            els.terminal.innerHTML += `<div class="log-line"><span class="log-msg error">API Error: ${err.message}</span></div>`;
        }
    }

    function connectLogs() {
        if (logSource) {
            logSource.close();
        }

        logSource = new EventSource('/api/logs');
        
        logSource.onmessage = (e) => {
            try {
                const data = JSON.parse(e.data);
                appendLog(data);
                
                // If summary event arrives, deployment finished
                if (data.level === 'summary') {
                    els.deployBtn.disabled = false;
                    els.statusDot.className = data.message.includes('Failed: 0') ? 'dot success' : 'dot error';
                    els.statusText.textContent = 'Deployment Completed';
                    logSource.close();
                }
            } catch (err) {
                console.error("Failed to parse log entry", err, e.data);
            }
        };

        logSource.onerror = (err) => {
            console.error("SSE Error", err);
            // It might just be an idle timeout, we don't necessarily want to show an error unless deploying is fully broken.
        };
    }

    function appendLog(entry) {
        const line = document.createElement('div');
        line.className = 'log-line';
        
        const timeFrag = `<span class="log-time">[${entry.time}]</span>`;
        const serverFrag = entry.server ? `<span class="log-server">${entry.server}</span> ` : '';
        
        let msgHtml = entry.message;
        // Basic escaping
        msgHtml = msgHtml.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
        
        // Convert newlines to breaks for multi-line output (like SSH results)
        if (entry.level === 'output') {
            msgHtml = msgHtml.replace(/\n/g, '<br/>');
        }

        const msgFrag = `<span class="log-msg ${entry.level}">${msgHtml}</span>`;
        
        line.innerHTML = `${timeFrag} ${serverFrag}${msgFrag}`;
        els.terminal.appendChild(line);
        
        // Auto-scroll Down
        els.terminal.scrollTop = els.terminal.scrollHeight;
    }

    // Event Listeners
    els.deployBtn.addEventListener('click', startDeploy);
    els.healthBtn.addEventListener('click', checkHealth);

    // Init
    loadConfig();
    
    // Connect to logs to listen to potential ongoing deployments initially
    connectLogs();
});
