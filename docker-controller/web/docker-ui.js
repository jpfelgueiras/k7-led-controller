// K7 UI extension API: 1
(() => {
  'use strict';
  let authMode = 'unknown';
  let csrfToken = null;
  let outputPolicy = 'native';
  let nativeRamp = null;
  let nativeRampBusy = false;
  let previewVersion = 0;
  let previewLease = null;

  const authDialog = `
    <dialog class="auth-dialog" id="dockerAuthDialog">
      <form id="dockerAuthForm">
        <h2>Sign in to the controller</h2>
        <p id="dockerAuthMessage">Authentication is required to manage this controller.</p>
        <label for="dockerAuthPassword">Password</label>
        <input id="dockerAuthPassword" type="password" autocomplete="current-password" required>
        <div class="auth-error" id="dockerAuthError" role="status"></div>
        <button type="submit" class="btn-primary-custom" style="width:100%">Sign in</button>
      </form>
    </dialog>
    <dialog class="auth-dialog" id="dockerPasswordDialog" aria-labelledby="dockerPasswordTitle">
      <form id="dockerPasswordForm">
        <h2 id="dockerPasswordTitle">Change administrator password</h2>
        <p>Saving signs you out on all devices.</p>
        <label for="dockerCurrentPassword">Current password</label>
        <input id="dockerCurrentPassword" type="password" autocomplete="current-password" required>
        <label for="dockerNewPassword">New password</label>
        <input id="dockerNewPassword" type="password" autocomplete="new-password" required>
        <label for="dockerConfirmPassword">Confirm new password</label>
        <input id="dockerConfirmPassword" type="password" autocomplete="new-password" required>
        <div class="auth-error" id="dockerPasswordError" role="status"></div>
        <button type="submit" class="btn-primary-custom">Save password</button>
        <button type="button" class="btn-secondary-custom" id="dockerPasswordCancel">Cancel</button>
      </form>
    </dialog>`;
  const template = `
    <section id="operationPolicyPanel" hidden>
      <label for="operationPolicy">Lamp output control</label>
      <select id="operationPolicy">
        <option value="native">Native lamp control</option>
        <option value="controller">Controller-managed output</option>
      </select>
      <p id="operationPolicyStatus" role="status"></p>
      <p id="operationPolicyError" role="alert"></p>
      <div id="nativeRestorePanel" hidden>
        <p>Physical Auto restoration is pending. The guarded restore may send one full ALL_SET and UTC clock value, then requires READ_ALL verification.</p>
        <button id="restoreNativeBtn" type="button" class="btn-danger-custom">Restore lamp to native Auto</button>
      </div>
      <p id="scheduleAdvice"></p>
      <div id="physicalScheduleControls">
        <button id="importLampSchedule" type="button" class="btn-primary-custom">Import lamp schedule to controller</button>
        <button id="readLampSchedule" type="button" class="btn-secondary-custom">Read lamp schedule</button>
        <button id="writeLampSchedule" type="button" class="btn-secondary-custom">Write saved schedule to lamp</button>
      </div>
    </section>
    <button id="dockerChangePassword" type="button" class="btn-secondary-custom" hidden>Change password</button>`;
  const previewControls = '<button type="button" class="btn-primary-custom" data-cap="manual_preview" onclick="cancelActivePreview()">Cancel Preview</button>';

  function showAuth(message, error = '') {
    const dialog = document.getElementById('dockerAuthDialog');
    if (!dialog) return;
    document.getElementById('dockerPasswordDialog').close();
    document.getElementById('dockerChangePassword').hidden = true;
    document.getElementById('dockerAuthMessage').textContent = message;
    document.getElementById('dockerAuthError').textContent = error;
    if (!dialog.open) dialog.showModal();
  }
  async function responseJSON(response) { return response.json().catch(() => ({})); }
  async function csrf() {
    let response, data;
    try {
      response = await fetch('/auth/csrf', {credentials:'same-origin', cache:'no-store'});
      data = await responseJSON(response);
    } catch (error) {
      authMode = 'unavailable';
      showAuth('Controller authentication is unavailable. Protected controller access is blocked.', error.message || 'Authentication service could not be reached.');
      return false;
    }
    if (response.ok && data.csrf_token) { csrfToken = data.csrf_token; return true; }
    return false;
  }
  function showDaylightState(enabled) {
    document.getElementById('reefOpen').textContent = 'Reef location & daylight' + (enabled ? ' · On' : '');
    for (const id of ['seasonalBtn','ssEnabled','ssMaxShift']) {
      const field = document.getElementById(id);
      field.disabled = enabled;
      if (enabled) field.title = 'Disable reef daylight before using fixed Seasonal Shift';
      else if (field.title.startsWith('Disable reef')) field.removeAttribute('title');
    }
  }

  function installReefSettings() {
    const opener = document.createElement('button');
    opener.className = 'btn-secondary-custom';
    opener.id = 'reefOpen';
    opener.textContent = 'Reef location & daylight';
    document.querySelector('#seasonalBtn').closest('[data-cap]').after(opener);
    document.body.insertAdjacentHTML('beforeend', `
      <dialog id="reefDialog" aria-labelledby="reefTitle">
        <button type="button" id="reefClose" aria-label="Close reef settings">×</button>
        <h2 id="reefTitle">Reef location</h2>
        <p>Shared with astronomical Lunar. Each effect can run independently.</p>
        <form id="reefForm">
          <div class="reefFields">
            <label>Reef site<select name="site"></select></label>
            <label>IANA time zone<input required name="timezone" placeholder="Pacific/Fiji"></label>
            <label>Latitude<input required name="latitude" type="number" step="any" min="-90" max="90"></label>
            <label>Longitude<input required name="longitude" type="number" step="any" min="-180" max="180"></label>
            <label>Alignment<select name="alignment"><option value="local">Aquarium time</option><option value="realtime">Real time</option></select></label>
            <label>Solar noon<input required type="time" name="noon"></label>
          </div>
          <h3>Seasonal daylight</h3>
          <label>Maximum change from saved day (± minutes)
            <input required type="number" min="0" max="1440" name="limit">
          </label>
          <label><input type="checkbox" name="compensate"> Compensate relative dose within channel limits</label>
          <p id="reefContext"></p>
          <button type="submit" class="btn-secondary-custom">Preview 12 months</button>
          <p id="reefMessage" role="status"></p>
          <div id="reefPreview" hidden>
            <table><thead><tr><th>Month</th><th>Sunrise</th><th>Sunset</th><th>Day</th><th>Dose</th></tr></thead><tbody></tbody></table>
            <p>* Day length limited. † Shorter days keep saved peaks. — No solar pair or usable curve. Dose estimates relative channel-hours before other effects. Saved day = 100%. No PAR calibration.</p>
          </div>
          <label><input type="checkbox" name="enabled"> Enable reef daylight</label>
          <p>Requires controller-managed output. Turn off fixed Seasonal Shift first. The saved schedule stays intact.</p>
          <button type="button" id="reefSave" class="btn-primary-custom">Save reef settings</button>
        </form>
      </dialog>`);
    const dialog = document.getElementById('reefDialog');
    const form = dialog.querySelector('form');
    const fields = form.elements;
    const message = dialog.querySelector('#reefMessage');
    const preview = dialog.querySelector('#reefPreview');
    const save = dialog.querySelector('#reefSave');
    const duration = m => Math.floor(m / 60) + ':' + String(m % 60).padStart(2, '0');
    let status, version = 0;
    function coordinates(site) {
      for (const key of ['latitude','longitude','timezone']) {
        fields[key].readOnly = fields.site.value !== 'custom';
        if (site) fields[key].value = site[key];
      }
    }
    function payload() {
      const [hour, minute] = fields.noon.value.split(':').map(Number);
      return {
        reef:{site:fields.site.value, latitude:fields.latitude.valueAsNumber, longitude:fields.longitude.valueAsNumber,
          timezone:fields.timezone.value.trim(), alignment:fields.alignment.value, noon_minutes:hour * 60 + minute},
        daylight:{enabled:fields.enabled.checked, limit_minutes:fields.limit.valueAsNumber, compensate:fields.compensate.checked}
      };
    }
    function invalidate() {
      version++;
      preview.hidden = true;
      save.disabled = true;
      message.textContent = '';
    }
    async function showPreview() {
      invalidate();
      const id = version;
      try {
        const data = await window.api('POST','/api/reef/preview',payload());
        if (id !== version) return;
        const table = preview.querySelector('tbody');
        table.replaceChildren();
        data.months.forEach((p, i) => {
          const row = table.insertRow();
          const name = 'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec'.split(' ')[i];
          for (const value of [name, p.sunrise || '—', p.sunset || '—',
            p.natural ? duration(p.duration || p.natural) + (p.limited ? '*' : '') : '—',
            p.duration ? Math.round(p.dose) + '%' + (p.capped ? '†' : '') : '—']) {
            row.insertCell().textContent = value;
          }
        });
        const p = data.today;
        fields.enabled.disabled = (!data.clock_valid || status.fixed) && !fields.enabled.checked;
        message.textContent = '21st of each month, ' + data.year + '. ' + (!data.clock_valid
          ? 'Reference year only. Clock untrusted. Daylight activation and scheduled output unavailable. ' + p.fallback
          : p.fallback
          ? p.fallback + '. Saved curve applies. Showing available solar events.'
          : 'Saved day ' + duration(p.original) + ' · Today ' + p.sunrise + '–' + p.sunset + ' · Solar noon ' + p.noon);
        preview.hidden = false;
        save.disabled = false;
      } catch (error) {
        if (id === version) message.textContent = 'Check the reef settings, controller clock and fixed Seasonal Shift. ' + error.message;
      }
    }
    form.oninput = event => {
      if (event.target !== fields.enabled) invalidate();
    };
    fields.site.onchange = () => coordinates(status.sites.find(p => p.site === fields.site.value));
    fields.alignment.onchange = () => { fields.noon.disabled = fields.alignment.value === 'realtime'; };
    form.onsubmit = event => { event.preventDefault(); showPreview(); };
    opener.onclick = async () => {
      invalidate();
      form.hidden = true;
      dialog.showModal();
      try {
        status = await window.api('GET','/api/reef/status');
        const {reef, daylight} = status;
        fields.site.replaceChildren(...status.sites.map(p => new Option(p.site,p.site)),new Option('Custom','custom'));
        fields.site.value = reef.site;
        coordinates(reef);
        fields.alignment.value = reef.alignment;
        fields.noon.value = duration(reef.noon_minutes).padStart(5,'0');
        fields.alignment.onchange();
        fields.limit.value = daylight.limit_minutes;
        fields.compensate.checked = daylight.compensate;
        fields.enabled.checked = daylight.enabled;
        fields.enabled.disabled = false;
        dialog.querySelector('#reefContext').textContent = status.timezone + ' · Manual shift ' + status.shift + ' min. ' +
          (status.fixed ? 'Fixed Seasonal Shift is on.' : 'Sunset before sunrise means the day crosses midnight.');
        form.hidden = false;
        await showPreview();
      } catch (error) { dialog.close(); window.setErr(error.message); }
    };
    dialog.querySelector('#reefClose').onclick = () => dialog.close();
    save.onclick = async () => {
      if (!form.reportValidity()) return;
      save.disabled = true;
      try {
        const saved = await window.api('POST','/api/reef/config',payload());
        showDaylightState(saved.daylight.enabled);
        dialog.close();
      } catch (error) {
        message.textContent = 'Could not save. Check the settings and disable fixed Seasonal Shift before enabling daylight. ' + error.message;
        save.disabled = false;
      }
    };
  }

  let refreshForecast = () => {};

  function installForecast() {
    const base = document.getElementById('schedChart').parentElement;
    const panel = base.parentElement;
    const desktop = !!document.getElementById('chartEffectiveBtn');
    const title = desktop ? document.getElementById('chartTitle') : panel.querySelector('.card-hd > span');
    const baseTitle = title.innerHTML;
    panel.classList.add('forecast-panel');
    if (!desktop) {
      base.insertAdjacentHTML('beforebegin', `<div class="forecast-modes">
        <button type="button" class="hdr-btn" id="chartBaseBtn" aria-pressed="true">Base</button>
        <button type="button" class="hdr-btn" id="chartEffectiveBtn" aria-pressed="false">Effective Today</button>
      </div>`);
    }
    const effectiveButton = document.getElementById('chartEffectiveBtn');
    const baseButton = document.getElementById('chartBaseBtn');
    const note = panel.querySelector('.channels-note');
    if (note) {
      note.removeAttribute('data-cap');
      note.classList.remove('cap-hidden');
      note.textContent = 'Save to Controller updates the base schedule. Effective Today uses saved settings.';
    }
    base.insertAdjacentHTML('afterend', `<section id="forecast" hidden>
      <div id="forecastInfo" role="status"></div>
      <div id="forecastEvents"></div>
      <div id="forecastPlot" hidden><canvas id="forecastChart" aria-label="Predicted lamp output by minute"></canvas></div>
      <div class="forecast-note">Saved schedule · one-minute targets. Delivery intervals, overrides and connection loss can affect lamp output. Shading suppresses lunar light only.</div>
    </section>`);
    const section = panel.querySelector('#forecast');
    const plot = section.querySelector('#forecastPlot');
    const info = section.querySelector('#forecastInfo');
    const events = section.querySelector('#forecastEvents');
    let chart, timer, version = 0;

    function display(data) {
      const {points, timezone, darkness} = data;
      const count = points.length;
      const start = Date.parse(data.start);
      const clock = new Intl.DateTimeFormat('en-GB', {
        timeZone: timezone, hour:'2-digit', minute:'2-digit', hourCycle:'h23',
        ...(count === 1440 ? {} : {timeZoneName:'short'})
      });
      const labels = Array.from({length:count}, (_,i) => clock.format(start + i * 60000));
      labels.push('24:00');
      const notices = [data.start.slice(0,10), timezone, 'Now ' + labels[data.now]];
      if (!data.managed) notices.push('Native control · managed schedule shown for reference');
      if (data.override) notices.push('Current override: ' + data.override + ' (excluded)');
      if (data.fallback) notices.push('Reef daylight inactive: ' + data.fallback);
      info.textContent = notices.join(' · ');
      const light = document.documentElement.dataset.theme === 'light';
      const text = light ? '#42516a' : '#b8c5d6';
      const markers = data.events.map(e => ({...e, color:e.name.startsWith('Sun') ?
        (light ? '#975300' : '#ffbd62') : (light ? '#455ec1' : '#a9baff')}));
      events.replaceChildren();
      function badge(label, color) {
        const item = document.createElement('span');
        item.textContent = label;
        item.style.color = color;
        events.append(item);
      }
      markers.forEach(e => badge(e.name + ' ' + labels[e.minute], e.color));
      darkness.forEach(([a,b]) => badge('Lunar dark ' + labels[a] + '–' + labels[b], text));
      const overlay = {
        id:'reefTimes',
        beforeDatasetsDraw({ctx,chartArea,scales}) {
          const x = i => scales.x.getPixelForValue(i);
          const {top,bottom} = chartArea;
          ctx.save();
          ctx.fillStyle = light ? 'rgba(57,62,137,.12)' : 'rgba(139,149,232,.16)';
          for (const [a,b] of darkness) ctx.fillRect(x(a),top,x(b)-x(a),bottom-top);
          for (const e of [...markers,{minute:data.now,color:light?'#007967':'#57dec6'}]) {
            ctx.setLineDash(e.name ? [4,4] : []);
            ctx.strokeStyle = e.color;
            ctx.beginPath();
            ctx.moveTo(x(e.minute),top);
            ctx.lineTo(x(e.minute),bottom);
            ctx.stroke();
          }
          ctx.restore();
        }
      };
      const datasets = DEVICES[data.device].channels.flatMap((name,i) => {
        if (hiddenChannels.has(name)) return [];
        const channel = CH[name];
        const values = points.map(row => row[i]);
        values.push(values[count-1]);
        return [{label:channel.label,data:values,borderColor:light ? channel.darkCss || channel.css : channel.css,
          borderWidth:1.75,pointRadius:0,pointHoverRadius:3,tension:0,stepped:'before',fill:false}];
      });
      chart?.destroy();
      plot.hidden = false;
      chart = new Chart(plot.querySelector('canvas'), {
        type:'line', data:{labels,datasets}, plugins:[overlay],
        options:{
          responsive:true, maintainAspectRatio:false, animation:false,
          interaction:{mode:'index',axis:'x',intersect:false},
          plugins:{
            dragData:false,
            legend:{position:'bottom',labels:{color:text,boxWidth:12,boxHeight:3,padding:12}},
            tooltip:{callbacks:{
              title:items => labels[Math.min(count-1,items[0].dataIndex)],
              label:item => item.dataset.label + ' ' + item.parsed.y + '%'
            }}
          },
          scales:{
            x:{ticks:{color:text,maxRotation:0,autoSkip:false,callback:(_,i) => {
              if (i===count) return '24:00';
              const interval = plot.clientWidth < 500 ? 360 : 180;
              return i%interval===0 && count-i>interval/2 ? labels[i] : '';
            }},grid:{display:false}},
            y:{min:0,max:100,ticks:{color:text,stepSize:20,callback:v => v+'%'},
              grid:{color:light?'#e1e6ee':'#303844'}}
          }
        }
      });
    }

    async function load(id) {
      if (section.hidden || id!==version || !csrfToken) return;
      try {
        const data = await window.api('GET','/api/schedule/forecast');
        if (id===version) display(data);
      } catch (err) {
        if (id!==version) return;
        chart?.destroy();
        chart = null;
        plot.hidden = true;
        events.replaceChildren();
        info.textContent = 'Prediction unavailable. Check the saved schedule, controller clock and connection. ' + err.message;
      }
    }
    refreshForecast = () => {
      if (section.hidden) return;
      clearTimeout(timer);
      const id = ++version;
      timer = setTimeout(() => load(id),150);
    };
    function select(active) {
      if (active) {
        const heading = 'Effective Today · Predicted lamp output';
        if (title.textContent !== heading) title.textContent = heading;
      } else if (!desktop) title.innerHTML = baseTitle;
      if (active === !section.hidden) return;
      panel.classList.toggle('show-forecast',active);
      section.hidden = !active;
      base.hidden = active;
      effectiveButton.setAttribute('aria-pressed',String(active));
      baseButton.setAttribute('aria-pressed',String(!active));
      version++;
      if (active) {
        info.textContent = 'Calculating predicted lamp output…';
        refreshForecast();
      } else {
        chart?.destroy();
        chart = null;
        plot.hidden = true;
        events.replaceChildren();
      }
    }
    if (desktop) {
      const modeObserver = new MutationObserver(() => select(effectiveButton.classList.contains('active')));
      modeObserver.observe(title,{childList:true});
      modeObserver.observe(effectiveButton,{attributes:true,attributeFilter:['class']});
    } else {
      effectiveButton.onclick = () => select(true);
      baseButton.onclick = () => select(false);
    }
    new MutationObserver(refreshForecast).observe(document.documentElement,{attributes:true,attributeFilter:['data-theme']});
    document.addEventListener('visibilitychange', () => { if (!document.hidden) refreshForecast(); });
    setInterval(() => { if (!document.hidden) refreshForecast(); },60000);
  }

  async function initialize() {
    installReefSettings();
    if (typeof Chart === 'undefined') {
      await loadScript('/static/vendor/chart.umd.min.js');
      await loadScript('/static/vendor/chartjs-plugin-dragdata.min.js');
    }
    const header = document.querySelector('[data-k7-ui-slot="header"]');
    const settings = document.querySelector('[data-k7-ui-slot="controller-settings"]');
    const preview = document.querySelector('[data-k7-ui-slot="preview-controls"]');
    if (!header || !settings || !preview) throw new Error('Shared UI is missing a required K7 extension slot');
    header.innerHTML = '<button id="dockerLogout" type="button" class="hdr-btn">Log out</button>';
    settings.innerHTML = template;
    preview.innerHTML = previewControls;
    installMoonCalendar();
    installForecast();
    document.body.insertAdjacentHTML('beforeend', authDialog);
    const logout = document.getElementById('dockerLogout');
    logout.addEventListener('click', logoutSession);
    document.getElementById('dockerAuthForm').addEventListener('submit', submitLogin);
    const change = document.getElementById('dockerChangePassword');
    const passwordDialog = document.getElementById('dockerPasswordDialog');
    const passwordForm = document.getElementById('dockerPasswordForm');
    change.addEventListener('click', () => passwordDialog.showModal());
    document.getElementById('dockerPasswordCancel').addEventListener('click', () => passwordDialog.close());
    passwordDialog.addEventListener('cancel', event => {
      if (passwordForm.querySelector('button').disabled) event.preventDefault();
    });
    passwordDialog.addEventListener('close', () => {
      passwordForm.reset();
      document.getElementById('dockerPasswordError').textContent = '';
    });
    passwordForm.addEventListener('submit', submitPasswordChange);
    document.getElementById('operationPolicy').addEventListener('change', saveOutputPolicy);
    document.getElementById('restoreNativeBtn').addEventListener('click', event => restoreNativeAuto(event.currentTarget));
    document.getElementById('importLampSchedule').addEventListener('click', event => importLampSchedule(event.currentTarget));
    document.getElementById('readLampSchedule').addEventListener('click', event => readLampSchedule(event.currentTarget));
    document.getElementById('writeLampSchedule').addEventListener('click', event => writeLampSchedule(event.currentTarget));
    document.getElementById('dockerLogout').style.display = '';
    // The dialog is mounted beside the settings so it remains in the document
    // on desktop and mobile while following the same platform theme.
    const dialog = document.getElementById('dockerAuthDialog');
    document.body.appendChild(dialog);
    let response, data;
    try {
      response = await fetch('/auth/csrf', {credentials:'same-origin', cache:'no-store'});
      data = await responseJSON(response);
    } catch (error) {
      authMode = 'unavailable';
      showAuth('Controller authentication is unavailable. Protected controller access is blocked.', error.message || 'Authentication service could not be reached.');
      return false;
    }
    if (response.ok && data.csrf_token) {
      csrfToken = data.csrf_token;
      change.hidden = false;
      authMode = 'required';
      return true;
    }
    if (response.status === 401) {
      authMode = 'required';
      showAuth('Sign in to continue. Your password and session token are never stored in this browser.');
      return false;
    }
    if (response.status === 404) {
      const discovery = await fetch('/api/capabilities', {credentials:'same-origin', cache:'no-store'});
      const info = await responseJSON(discovery);
      if (discovery.ok && ['esp32','pc_bridge'].includes(info.platform)) {
        authMode = 'legacy';
        return {platform:info.platform, transport:info.transport || 'controller', capabilities:info.capabilities || {}};
      }
    }
    authMode = 'unavailable';
    showAuth('Controller authentication is unavailable. Protected controller access is blocked.', `Authentication setup failed (HTTP ${response.status}).`);
    return false;
  }

  function loadScript(src) {
    return new Promise((resolve, reject) => {
      const script = document.createElement('script');
      script.src = src;
      script.onload = resolve;
      script.onerror = () => reject(new Error('Unable to load required chart support'));
      document.head.appendChild(script);
    });
  }
  async function submitLogin(event) {
    event.preventDefault();
    const input = document.getElementById('dockerAuthPassword');
    const password = input.value;
    document.getElementById('dockerAuthError').textContent = '';
    try {
      const response = await fetch('/auth/login', {method:'POST', credentials:'same-origin', cache:'no-store', headers:{'Content-Type':'application/json'}, body:JSON.stringify({password})});
      const data = await responseJSON(response);
      if (!response.ok || !data.ok) throw new Error(data.error || `Sign in failed (HTTP ${response.status}).`);
      input.value = '';
      if (!await csrf()) throw new Error('Sign in succeeded, but the CSRF session could not be refreshed.');
      location.reload();
    } catch (error) {
      input.value = '';
      document.getElementById('dockerAuthError').textContent = error.message;
    }
  }
  async function submitPasswordChange(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const save = form.querySelector('button[type="submit"]');
    if (save.disabled) return;
    const message = document.getElementById('dockerPasswordError');
    const current = document.getElementById('dockerCurrentPassword');
    const next = document.getElementById('dockerNewPassword');
    const confirm = document.getElementById('dockerConfirmPassword');
    if (next.value !== confirm.value) {
      message.textContent = 'New passwords do not match.';
      confirm.focus();
      return;
    }
    message.textContent = '';
    save.textContent = 'Saving…';
    for (const control of form.elements) control.disabled = true;
    try {
      const result = await request({method:'POST', url:'/auth/password',
        body:{current_password:current.value, new_password:next.value}});
      if (!result.value.ok) throw new Error('Password change could not be confirmed.');
      csrfToken = null;
      showAuth('Password changed. Sign in with your new password.');
    } catch (error) {
      if (error.status === 409 || (error.status === 403 && error.message === 'CSRF validation failed')) {
        csrfToken = null;
        showAuth('Session changed. Sign in again.');
      } else {
        current.value = '';
        if (error.status === 429) message.textContent = 'Too many attempts. Wait a moment and try again.';
        else message.textContent = error.status ? error.message : 'Could not confirm the change. Check your connection and sign in again.';
      }
    } finally {
      for (const control of form.elements) control.disabled = false;
      save.textContent = 'Save password';
    }
  }
  async function logoutSession() {
    try {
      const response = await fetch('/auth/logout', {method:'POST', credentials:'same-origin', cache:'no-store', headers:{'Content-Type':'application/json','X-CSRF-Token':csrfToken || ''}, body:'{}'});
      const data = await responseJSON(response);
      if (!response.ok || !data.ok) throw Object.assign(new Error(data.error || `Sign out failed (HTTP ${response.status}).`), {status:response.status});
      csrfToken = null;
      location.reload();
    } catch (error) {
      if (error.status === 401) showAuth('Your session expired. Sign in again to continue.');
      else if (window.setErr) window.setErr(error.message);
    }
  }
  function renderNativeRamp() {
    const panel = document.getElementById('nativeRampPanel');
    if (!panel) return;
    const active = nativeRamp?.native_auto === true;
    panel.hidden = !active && (outputPolicy !== 'native' || nativeRamp?.native_auto !== false ||
      !document.getElementById('nativeRestorePanel').hidden);
    const button = document.getElementById('nativeRampButton');
    button.disabled = nativeRampBusy;
    button.textContent = active ? 'Stop & restore Auto' : 'Start native Auto ramp';
    const hour = value => String(value).padStart(2, '0') + ':00 UTC';
    const lines = [active ? 'Native Auto ramp' : 'Experimental · Writes the full schedule and UTC clock.'];
    if (active) {
      if (nativeRamp.temporary_hour != null) lines.push('Temporary row: ' + hour(nativeRamp.temporary_hour));
      if (nativeRamp.pending_hour != null) lines.push('Unverified row: ' + hour(nativeRamp.pending_hour));
      if (nativeRamp.recovery_pending) lines.push('Recovery pending');
      if (nativeRamp.conflict) lines.push('Paused: ' + nativeRamp.conflict + '. Review the lamp, reconcile the original Auto configuration, then stop.');
    }
    document.getElementById('nativeRampStatus').textContent = lines.join(' · ');
    document.getElementById('rampInterval').disabled = active || nativeRampBusy;
    document.getElementById('rampBtn').hidden = active;
    document.querySelector('#rampTick, #rampSub').hidden = active;
    document.getElementById('operationPolicy').disabled = active || nativeRampBusy;
    document.getElementById('writeLampSchedule').disabled = active || nativeRampBusy;
    if (active) document.getElementById('importLampSchedule').hidden = true;
  }

  async function toggleNativeRamp() {
    if (nativeRampBusy) return;
    const active = nativeRamp.native_auto;
    nativeRampBusy = true;
    renderNativeRamp();
    try {
      if (active) {
        await window.api('POST', '/api/ramp/stop');
        window.setOk('Original native Auto schedule verified.');
      } else {
        const data = await window.api('GET', '/api/lamp/schedule');
        if (data.physical.mode !== 'auto' || data.physical.device !== data.saved.device ||
            JSON.stringify(data.physical.schedule) !== JSON.stringify(data.saved.schedule)) {
          throw new Error('Review the lamp in Auto and match its schedule to the controller before starting.');
        }
        if (!confirm(`Start experimental Native Auto Smooth Ramp at ${nativeRamp.interval_minutes}-minute intervals?\n\nUse the original hourly rows as UTC. Each change writes all 24 rows, original manual registers and the UTC clock, including recovery after restart and restoration on stop or shutdown. The lamp may retain a temporary row through an outage. Do not edit the lamp elsewhere. Use under supervision only.`)) return;
        await window.api('POST', '/api/ramp/start', {
          mode:'native_auto', consent:true, confirm_utc_clock_write:true,
          saved_digest:data.saved_digest, physical_digest:data.physical_digest
        });
        window.setOk('Native Auto ramp started.');
      }
    } catch (error) {
      window.setErr(error.message);
    } finally {
      nativeRampBusy = false;
      try { await window.api('GET', '/api/ramp/status'); } catch (error) { window.setErr(error.message); }
      await refreshControllerStatus();
      renderNativeRamp();
    }
  }

  function showRampInterval(minutes) {
    if (![2, 5, 10, 15].includes(minutes)) return;
    let select = document.getElementById('rampInterval');
    if (!select) {
      const status = document.querySelector('#rampTick, #rampSub');
      if (!status) return;
      status.insertAdjacentHTML('afterend', `<label class="ramp-interval">Interval
        <select id="rampInterval" aria-label="Smooth Ramp interval">
          <option value="2">2 min</option><option value="5">5 min</option>
          <option value="10">10 min</option><option value="15">15 min</option>
        </select></label>
        <div id="nativeRampPanel" hidden>
          <div id="nativeRampStatus" role="status"></div>
          <button type="button" class="btn-secondary-custom" id="nativeRampButton"></button>
        </div>`);
      document.getElementById('nativeRampButton').addEventListener('click', toggleNativeRamp);
      select = document.getElementById('rampInterval');
      select.addEventListener('change', async () => {
        select.disabled = true;
        try {
          const saved = await window.api('POST', '/api/config', {ramp_interval_minutes:Number(select.value)});
          select.dataset.saved = String(saved.interval_minutes);
          window.setOk('Smooth Ramp interval saved.');
        } catch (error) {
          window.setErr(error.message);
        } finally {
          select.disabled = false;
          showRampInterval(Number(select.dataset.saved));
        }
      });
      const info = document.querySelector('#rampFlyout .fx-flyout-row span');
      if (info) info.textContent = 'Shorter intervals give smaller brightness steps. The controller also updates at hour boundaries and after reconnecting.';
      const notice = document.querySelectorAll('#rampConsentBody p');
      notice[1].textContent = 'This controller sends live Manual levels, not schedule writes. If the connection fails, the lamp may hold its last brightness. Use only under supervision.';
    }
    if (select.disabled) return;
    select.dataset.saved = String(minutes);
    select.value = String(minutes);
    document.querySelector('#rampConsentBody p').textContent =
      `Smooth Ramp normally updates brightness every ${minutes} minutes. Hour boundaries, effect changes and reconnection can trigger earlier updates.`;
  }

  function installMoonCalendar() {
    const track = document.getElementById('lmTrackMoonrise');
    const row = track.parentElement.parentElement;
    row.insertAdjacentHTML('afterend', '<button type="button" class="hdr-btn" id="moonOptions">Astronomical Lunar · 30 days</button>');
    document.body.insertAdjacentHTML('beforeend', `<dialog id="moonDialog" aria-labelledby="moonHeading">
      <form id="moonForm">
        <button type="button" class="hdr-btn" id="closeMoon" style="float:right">Close</button>
        <h2 id="moonHeading">Reef moonlight</h2>
        <p>Uses your Reef Location, even with Seasonal Shift off. Set the night window, blue limit and daytime cutoff in Lunar settings.</p>
        <label><input id="moonMode" type="checkbox"> Use astronomical timing</label>
        <label><input id="moonScale" type="checkbox"> Dim with lower elevation</label>
        <label>Dark from <input required type="time" id="moonDark"></label>
        <label>Dark minutes <input required type="number" min="0" max="1440" id="moonMinutes"></label>
        <p>Darkness suppresses lunar light only. Other schedules and overrides still apply. During an outage the lamp may hold its last output.</p>
        <button class="hdr-btn" type="submit">Save timing</button>
        <button class="hdr-btn" type="button" id="moonRefresh">Refresh calendar</button>
        <p id="moonInfo" role="status"></p>
        <div id="moonDays"></div>
      </form></dialog>`);
    const el = id => document.getElementById(id);
    async function calendar() {
      el('moonDays').replaceChildren();
      el('moonInfo').textContent = 'Calculating…';
      try {
        const {days,timezone} = await window.api('GET','/api/lunar/calendar');
        el('moonInfo').textContent = 'Potential lunar output in ' + timezone + ' with auto-schedule running. Rise and set are mapped to aquarium time. Phase at midday.';
        for (const day of days) {
          const card = document.createElement('article');
          const title = document.createElement('strong');
          title.textContent = day.date + ' · ' + day.phase + ' · ' + day.illumination + '%';
          const events = document.createElement('div');
          events.textContent = 'Rise ' + (day.rise || '—') + ' · Set ' + (day.set || '—') + ' · Dark ' + (day.darkness || 'off');
          const windows = document.createElement('div');
          windows.textContent = day.windows.length ? day.windows.join(', ') + ' · peak ' + day.peak + '%' : 'No moonlight';
          card.append(title, events, windows);
          el('moonDays').append(card);
        }
      } catch (e) { el('moonInfo').textContent = e.message; }
    }
    el('closeMoon').onclick = () => el('moonDialog').close();
    el('moonRefresh').onclick = calendar;
    el('moonOptions').onclick = async () => {
      try {
        const d = await window.api('GET','/api/lunar/status');
        el('moonMode').checked = d.astronomical;
        el('moonScale').checked = d.scale_elevation;
        el('moonDark').value = d.dark_start || '01:00';
        el('moonMinutes').value = d.dark_start ? d.dark_minutes : 240;
        el('moonDays').replaceChildren();
        el('moonInfo').textContent = 'Save astronomical timing to calculate the next 30 days. This replaces approximate tracking.';
        el('moonDialog').showModal();
        if (d.astronomical) await calendar();
      } catch (e) { window.setErr(e.message); }
    };
    el('moonForm').onsubmit = async event => {
      event.preventDefault();
      const astronomical = el('moonMode').checked;
      try {
        await window.api('POST','/api/lunar/schedule',{astronomical,track_moonrise:false,
          scale_elevation:el('moonScale').checked,dark_start:el('moonDark').value,dark_minutes:Number(el('moonMinutes').value)});
        track.checked = false;
        if (astronomical) await calendar();
        else {
          el('moonDays').replaceChildren();
          el('moonInfo').textContent = 'Fixed timing saved. You can enable approximate tracking in Lunar settings.';
        }
      } catch (e) { el('moonInfo').textContent = e.message; }
    };
  }

  async function request({method, url, body}) {
    if (authMode === 'legacy') return undefined;
    if (authMode !== 'required') throw new Error('Controller authentication has not been established.');
    if (!csrfToken && !['GET','HEAD','OPTIONS'].includes(method.toUpperCase())) {
      showAuth('Sign in to continue.');
      throw new Error('Sign in is required.');
    }
    const headers = {'Content-Type':'application/json'};
    if (!['GET','HEAD','OPTIONS'].includes(method.toUpperCase())) headers['X-CSRF-Token'] = csrfToken;
    const options = {method, headers, credentials:'same-origin', cache:'no-store'};
    if (body !== undefined) options.body = JSON.stringify(body);
    const response = await fetch(url, options);
    const data = await responseJSON(response);
    if (response.status === 401) {
      csrfToken = null;
      if (!document.getElementById('dockerAuthDialog').open) showAuth('Your session expired. Sign in again to continue.');
      throw Object.assign(new Error(data.error || 'Authentication required.'), {status:401});
    }
    if (!response.ok || data.error) throw Object.assign(new Error(data.error || response.statusText), {status:response.status});
    if (method === 'POST' && url !== '/api/reef/preview') refreshForecast();
    if (url === '/api/seasonal/status') showDaylightState(!!data.reef_daylight);
    if (url === '/api/lunar/status' || url === '/api/lunar/schedule') {
      const row = document.getElementById('lmTrackMoonrise').parentElement.parentElement;
      row.style.display = data.astronomical ? 'none' : '';
      document.getElementById('moonOptions').textContent = data.astronomical ? 'Astronomical timing on · 30 days' : 'Astronomical Lunar · 30 days';
      if (data.astronomical && data.status_available !== false) setTimeout(() => {
        const hint = document.getElementById('lmWindowHint') || document.getElementById('lmHint');
        if (hint) hint.textContent = 'Reef moonlight within ' + data.start + '–' + data.end + ' when above the horizon. See calendar for effective times.';
        const summary = document.getElementById('lunarTonight') || document.getElementById('lunarSub');
        if (summary) summary.textContent = data.phase_name + ' · ' + data.illumination + '% illuminated · reef timing';
      },0);
    }
    if (url === '/api/ramp/status') {
      nativeRamp = data;
      showRampInterval(data.interval_minutes);
      renderNativeRamp();
    }
    return {handled:true, value:data};
  }

  async function preview(channels) {
    const version = ++previewVersion;
    const result = await window.api('POST', '/api/preview', {channels, duration_ms:10000});
    const lease = result && result.preview;
    if (version !== previewVersion) {
      if (lease?.generation) { try { await window.api('POST', '/api/preview/cancel', {generation:lease.generation}); } catch (_) {} }
      return;
    }
    previewLease = lease && lease.generation ? lease : null;
    return previewLease;
  }
  async function cancelPreview() {
    ++previewVersion;
    const lease = previewLease;
    previewLease = null;
    if (!lease?.generation) return;
    try { await window.api('POST', '/api/preview/cancel', {generation:lease.generation}); } catch (_) {}
  }

  async function refreshControllerStatus() {
    const panel = document.getElementById('operationPolicyPanel');
    if (!panel) return;
    try {
      const {operation, lamp, clock} = await window.api('GET', '/api/controller/status');
      if (!operation) return;
      outputPolicy = operation.policy;
      panel.hidden = false;
      const native = outputPolicy === 'native';
      const pending = operation.restoration === 'restoration_pending';
      document.getElementById('importLampSchedule').hidden = !native || pending;
      const advice = document.getElementById('scheduleAdvice');
      advice.textContent = !native || pending ? '' : operation.physical_mode === 'manual'
        ? 'Switch the lamp to Auto in the official app before importing its schedule.'
        : operation.configuration_sync === 'different'
          ? 'Managed output requires matching schedules and lamp models. To keep changes from the official app, import the lamp schedule here.'
          : 'The chart shows the saved controller schedule. Read lamp schedule downloads a comparison. Import copies the lamp’s Auto schedule to the controller.';
      const ramp = document.getElementById('rampBtn');
      if (ramp) {
        ramp.disabled = native;
        let hint = document.getElementById('rampPolicyHint');
        if (!hint) {
          hint = document.createElement('div');
          hint.id = 'rampPolicyHint';
          hint.className = 'fx-sub';
          hint.textContent = 'Standard ramp requires controller-managed output.';
          document.querySelector('#rampTick, #rampSub')?.after(hint);
        }
        hint.hidden = !native || operation.override === 'native_ramp';
      }
      const select = document.getElementById('operationPolicy');
      if (!select.disabled && document.activeElement !== select) select.value = outputPolicy;
      const mode = value => value === 'auto' ? 'Auto' : value === 'manual' ? 'Manual' : 'unknown';
      const sync = operation.policy === 'native'
        ? {matches:'Physical Auto and schedule match', different:'Physical mode or schedule differs', unknown:'Unknown'}
        : {matches:'Managed output matches controller configuration', different:'Managed output differs from controller configuration', unknown:'Unknown'};
      const restoration = {none:'None', controller_reconciliation:'Controller reconciliation needs physical verification', requires_explicit_publication:'Publish the intended mode explicitly', awaiting_readback:'Awaiting physical readback', restoration_pending:'Physical Auto restoration pending', native_ramp_pending:'Native ramp recovery pending'};
      const effectName = {preview:'Preview', feed:'Feed', maintenance:'Maintenance', smooth_ramp:'Smooth Ramp', native_ramp:'Native Auto Smooth Ramp', lunar:'Lunar cycle'};
      const effects = operation.override ? [(effectName[operation.override] || operation.override) + (operation.remaining_seconds == null ? '' : ` (${operation.remaining_seconds} s remaining)`)] : [];
      const available = operation.policy !== 'controller' ? 'unavailable (native-first operation)' : !lamp || lamp.connection !== 'connected' ? 'unavailable (lamp disconnected)' : !clock || clock.validity !== 'valid' ? 'unavailable (host clock untrusted)' : 'available while controller and lamp remain connected';
      const verified = operation.physical_mode === 'auto' && operation.configuration_sync === 'matches';
      document.getElementById('operationPolicyStatus').textContent = [
        `Intended mode: ${mode(operation.intended_mode)}`,
        `Controller-managed output: ${operation.policy === 'controller' ? 'on' : 'off'}`,
        `Last READ_ALL mode: ${mode(operation.physical_mode)}`,
        `Native Auto: ${verified ? 'verified for active mode and schedule' : 'not verified'}`,
        `Configuration: ${sync[operation.configuration_sync] || 'Unknown'}`,
        ...(operation.policy === 'native' ? ['Saved manual preferences: retained independently'] : []),
        `Active effects: ${effects.length ? effects.join(', ') : 'none'}`,
        `Managed effects: ${available}`,
        `Restoration: ${restoration[operation.restoration] || 'Unknown'}`,
        `Autonomous fallback: ${operation.autonomous_fallback}`,
      ].join(' · ');
      document.getElementById('nativeRestorePanel').hidden = operation.restoration !== 'restoration_pending';
      renderNativeRamp();
      if (typeof window.refreshLunarOutputStatus === 'function') await window.refreshLunarOutputStatus();
      return operation;
    } catch (_) {
      document.getElementById('nativeRestorePanel').hidden = true;
      if (!panel.hidden) document.getElementById('operationPolicyStatus').textContent = 'Lamp operating status unavailable';
    }
  }
  async function saveOutputPolicy() {
    const select = document.getElementById('operationPolicy');
    const error = document.getElementById('operationPolicyError');
    error.textContent = '';
    select.disabled = true;
    try {
      if (select.value !== 'controller' || confirm('Controller-managed output can put the lamp in Manual. If the controller or Wi-Fi fails, the lamp may hold its last output. Enable controller-managed output?')) {
        const result = await window.api('POST', '/api/config', {output_policy:select.value});
        select.value = result.output_policy;
      }
    } catch (e) {
      error.textContent = select.value === 'controller' && e.status === 503
        ? 'Could not verify native Auto. Check the lamp connection, model, schedule and restoration status below.'
        : e.message || 'Could not change output control';
    }
    finally { select.disabled = false; select.blur(); await refreshControllerStatus(); }
  }

  async function importLampSchedule(button) {
    const message = document.getElementById('operationPolicyError');
    message.textContent = '';
    button.disabled = true;
    try {
      const data = await window.api('GET', '/api/lamp/schedule');
      if (data.restoration_pending) throw new Error('Complete native restoration before importing.');
      if (data.physical.mode !== 'auto') throw new Error('Switch the lamp to Auto before importing.');
      if (data.physical.device !== data.saved.device) throw new Error('Reconcile the lamp model before importing.');
      const changed = data.physical.schedule.filter((row, i) => row.some((value, j) => value !== data.saved.schedule[i][j]));
      if (data.schedule_known && !changed.length && data.saved.mode === 'auto') {
        message.textContent = 'The saved Auto schedule already matches the lamp.';
        return;
      }
      const hours = changed.map(row => String(row[0]).padStart(2, '0') + ':00').join(', ');
      if (!confirm(`Import the lamp’s Auto schedule to the controller? This replaces the saved schedule and unsaved edits, clears the preset and day shift, and selects Auto. Manual preferences are kept. Nothing is written to the lamp.\n\nChanged hours: ${hours || 'none'}`)) return;
      await window.api('POST', '/api/lamp/schedule/import', {saved_digest:data.saved_digest, physical_digest:data.physical_digest});
      localStorage.removeItem('k7-activePreset');
      await window.readFromDevice();
      message.textContent = 'Imported the lamp schedule. Controller-managed output remains off.';
    } catch (error) {
      message.textContent = error.status === 400 ? 'Schedule or operating state changed. Review the current settings and retry the import.' : error.message;
    } finally {
      button.disabled = false;
      await refreshControllerStatus();
    }
  }

  async function readLampSchedule(button) {
    button.disabled = true;
    try {
      const data = await window.api('GET', '/api/lamp/schedule');
      const stamp = new Date().toISOString().replace(/[:.]/g, '-');
      window.downloadJson(`k7-lamp-readback-${stamp}.json`, data);
      window.setOk(`Physical schedule readback downloaded (${data.physical?.schedule?.length || 0} rows).`);
    } catch (error) { window.setErr(error.message); }
    finally { button.disabled = false; }
  }
  async function writeLampSchedule(button) {
    button.disabled = true;
    let attempted = false;
    try {
      const data = await window.api('GET', '/api/lamp/schedule');
      if (!data.saved || !Array.isArray(data.saved.schedule) || data.saved.schedule.length !== 24) throw new Error('A complete saved 24-hour schedule is required before publishing.');
      if (data.physical.device !== data.saved.device) throw new Error('Lamp model differs from the saved schedule model. Reconcile the model first.');
      const rows = data.saved.schedule.filter((row, i) => row.some((value, j) => value !== data.physical.schedule[i][j]));
      if (!confirm(`Publish the saved schedule to the lamp with one ALL_SET and the current UTC clock? This can change the aquarium lighting immediately.\n\nRows changed: ${rows.length}. Lamp mode: ${data.physical.mode} → ${data.saved.mode}. Manual values: ${data.physical.manual.join(', ')} → ${data.saved.manual.join(', ')}.`)) return;
      attempted = true;
      const sent = await window.api('POST', '/api/lamp/schedule', {saved_digest:data.saved_digest, physical_digest:data.physical_digest, confirm_utc_clock_write:true});
      const readback = await window.api('GET', '/api/lamp/schedule');
      const verified = readback.saved_digest === data.saved_digest && readback.matches_saved;
      window.downloadJson('k7-lamp-write-readback.json', {...readback, write:sent});
      if (!verified) throw new Error('Readback differs from the submitted schedule, mode or manual values.');
      window.setOk(`Readback matches all 24 rows, mode and manual values. UTC clock sent: ${sent.clock_utc}.`);
    } catch (error) { window.setErr(error.message + (attempted ? ' Read the lamp before retrying.' : '')); }
    finally { button.disabled = false; }
  }
  async function restoreNativeAuto(button) {
    button.disabled = true;
    let attempted = false;
    try {
      const data = await window.api('GET', '/api/lamp/schedule');
      const target = data.restore_target;
      if (!data.restoration_pending || !target || !data.restore_target_digest) throw new Error('No verified native restoration target is available.');
      if (data.physical.device !== target.device) throw new Error('Lamp model differs from the saved native target.');
      if (data.physical_digest === data.restore_target_digest) {
        if (!confirm('READ_ALL already matches native Auto, all 24 original rows, and all six manual registers. Clear the local pending state without sending ALL_SET?')) return;
      } else {
        const rows = target.schedule.filter((row, i) => row.some((value, j) => value !== data.physical.schedule[i][j]));
        if (!confirm(`Restore native Auto with one ALL_SET containing the saved schedule and manual registers, plus the current UTC clock? The lamp light may change immediately.\n\nRows differing from target: ${rows.length}. Mode: ${data.physical.mode} → auto. Manual values: ${data.physical.manual.join(', ')} → ${target.manual.join(', ')}. The operation will only clear pending after READ_ALL verifies every value.`)) return;
      }
      attempted = true;
      const result = await window.api('POST', '/api/lamp/restore-native', {restore_target_digest:data.restore_target_digest, physical_digest:data.physical_digest, confirm_utc_clock_write:true});
      const readback = await window.api('GET', '/api/lamp/schedule');
      const sameRows = target.schedule.length === 24 && target.schedule.every((row, i) => row.length === readback.physical.schedule[i]?.length && row.every((value, j) => value === readback.physical.schedule[i][j]));
      const sameManual = target.manual.length === 6 && target.manual.every((value, i) => value === readback.physical.manual[i]);
      const verified = result.verified === true && !readback.restoration_pending && readback.physical_digest === data.restore_target_digest && readback.physical.mode === 'auto' && sameRows && sameManual;
      if (!verified) throw new Error('Physical restoration did not pass complete readback verification; pending state remains visible.');
      window.setOk('READ_ALL verified physical Auto, all 24 original rows, and all six manual registers.');
      await refreshControllerStatus();
    } catch (error) { window.setErr(error.message + (attempted ? ' Read lamp status before any retry.' : '')); }
    finally { button.disabled = false; }
  }

  async function deviceChange({device, label = device}) {
    if (!confirm(`Reconcile the controller for ${label}? This validates model-specific schedule data before any output.`)) return false;
    return {device, reconcile:true};
  }
  async function refreshTimedMode(kind) {
    const status = await window.api('GET', `/api/${kind}/status`);
    if (typeof window.applyTimedModeStatus === 'function') window.applyTimedModeStatus(kind, status);
    else if (kind === 'feed' && typeof window.applyFeedStatus === 'function') window.applyFeedStatus(status);
    else if (kind === 'maintenance' && typeof window.applyMaintenanceUI === 'function') window.applyMaintenanceUI(status);
  }
  function timedModeStatus(kind, status) {
    if (!status) return false;
    const unavailable = status.state === 'suspended' || status.remaining_available === false ||
      (status.active && !Number.isFinite(status.remaining));
    if (!unavailable) return false;
    const feed = kind === 'feed';
    const active = !!status.active || status.state === 'suspended';
    if (feed) window.setFeedBtn(active); else window.setMaintenanceBtn(active);
    if (feed) { clearInterval(feedCountdownInterval); feedCountdownInterval = null; feedRemaining = 0; }
    else { clearInterval(maintenanceCountdownInterval); maintenanceCountdownInterval = null; maintenanceRemaining = 0; }
    const label = feed ? 'feedSub' : 'maintenanceSub';
    document.getElementById(label).textContent = status.state === 'suspended'
      ? 'Suspended · clock unavailable'
      : `Active · remaining time unavailable${feed ? '' : ` · ${status.intensity ?? 70}%`}`;
    return true;
  }
  function capabilitiesLoaded() {
    if (typeof window.setLunarBtn === 'function') window.setLunarBtn(!!(window.lunarState && (window.lunarState.enabled || window.lunarState.active)));
  }
  function capabilityUI() {
    const button = document.getElementById('pushBtn');
    const note = document.querySelector('.cap-note');
    if (button) button.textContent = 'Save to Controller';
    if (note) note.textContent = 'Master applies live. Colour caps apply when you save to the controller. Tap the lock to adjust.';
  }
  function nativeFirst() { return outputPolicy !== 'controller'; }
  function readDevice(state) { return state && state.device ? state.device : undefined; }
  function profileDeviceMatches(profile, currentDevice) {
    if (profile?.device && currentDevice && profile.device !== currentDevice) {
      window.setErr(`Profile is for ${profile.device}; reconcile the controller model before loading it.`);
      return false;
    }
    return true;
  }
  function manualPayload(values, channels, caps, hidden) {
    const output = Array(6).fill(0);
    channels.forEach((channel, index) => {
      output[index] = hidden.includes(channel) ? 0 :
        Math.min(100, Math.round((values[index] || 0) * (caps[channel] ?? 100) / 100));
    });
    return output;
  }
  function previewPayload(kind, values, context) {
    const output = Array.from(values);
    const peaks = context.channels.map((_, index) =>
      Math.max(0, ...context.schedule.map(item => item[2 + index] || 0)));
    context.channels.forEach((channel, index) => {
      if (context.hidden.includes(channel)) { output[index] = 0; return; }
      if (kind === 'manual') {
        output[index] = Math.min(100, Math.round((values[index] || 0) * (context.caps[channel] ?? 100) / 100));
      } else if (kind === 'schedule' && !context.alreadyScaled) {
        output[index] = Math.min(100, Math.round((values[index] || 0) * (context.caps[channel] ?? 100) / Math.max(1, peaks[index])));
      }
    });
    return output;
  }
  function channelVisibilityEnabled() { return true; }
  function channelPreferences() {
    try {
      const caps = JSON.parse(localStorage.getItem('k7-channelCaps') || '{}');
      const hidden = JSON.parse(localStorage.getItem('k7-hiddenChannels') || '[]');
      return {caps: caps && typeof caps === 'object' ? caps : {}, hidden: Array.isArray(hidden) ? hidden : []};
    } catch(_) { return {caps:{}, hidden:[]}; }
  }
  function saveChannelPreferences(device, caps, hidden) {
    const prefs = channelPreferences();
    prefs.caps[device] = {...(prefs.caps[device] || {}), ...caps};
    localStorage.setItem('k7-channelCaps', JSON.stringify(prefs.caps));
    localStorage.setItem('k7-hiddenChannels', JSON.stringify(hidden));
    if (JSON.stringify(hidden) !== JSON.stringify(prefs.hidden)) refreshForecast();
  }

  window.K7UIExtensions.register({
    apiVersion:1,
    initialize,
    request,
    preview,
    cancelPreview,
    refreshControllerStatus,
    deviceChange,
    refreshTimedMode,
    timedModeStatus,
    capabilitiesLoaded,
    capabilityUI,
    nativeFirst,
    readDevice,
    profileDeviceMatches,
    manualPayload,
    previewPayload,
    channelVisibilityEnabled,
    channelPreferences,
    saveChannelPreferences,
  });
})();
