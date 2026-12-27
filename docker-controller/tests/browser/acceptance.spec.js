import { expect } from '@playwright/test';
import { test } from './controller.js';

const zero = [0, 0, 0, 0, 0, 0];

// The pages poll regularly. Close pollers and routes before stopping their server.
test.afterEach(async ({ context }) => {
  await context.close();
});

function api(page, path, body, includeToken = true) {
  return page.evaluate(async ({ path, body, includeToken }) => {
    const headers = {};
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json';
      if (includeToken) {
        const session = await fetch('/auth/csrf');
        headers['X-CSRF-Token'] = (await session.json()).csrf_token;
      }
    }
    const response = await fetch(path, {
      method: body === undefined ? 'GET' : 'POST',
      headers, body: JSON.stringify(body),
    });
    return { status: response.status, data: await response.json() };
  }, { path, body, includeToken });
}

async function login(page, controller, managed = false) {
  await page.goto(controller.url);
  await expect(page.getByRole('heading', { name: 'Sign in to the controller' })).toBeVisible();
  expect((await api(page, '/api/controller/status')).status).toBe(401);
  await page.getByLabel('Password', { exact: true }).fill(controller.password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Log out' })).toBeVisible();
  await waitForSchedule(page);
  if (managed) expect((await api(page, '/api/config', { output_policy: 'controller' })).status).toBe(200);
}

async function waitForSchedule(page) {
  await expect(page.locator('#statusMsg')).toContainText(/auto/i);
  await expect(page.locator('#readBtn')).toBeEnabled();
}

async function responseFromAction(page, path, action) {
  const [response] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === path && r.request().method() === 'POST', { timeout: 5000 }),
    action(),
  ]);
  expect(Boolean(await response.request().headerValue('x-csrf-token'))).toBe(true);
  return response;
}

function channelPrefs(page, mobile) {
  const rows = page.locator(mobile ? '#chanCaps .ch-row' : '#chScaleBar .ch-row');
  return {
    rows, white: rows.nth(0).getByRole('slider'),
    blueEye: rows.nth(1).getByRole('button'),
  };
}

for (const [model, count] of [['k7mini', 3], ['k7pro', 6]]) {
  test(model + ' caps and visibility stay local until the exact schedule is pushed', async ({ page, browser, controller, isMobile }) => {
    await login(page, controller);
    const schedule = Array.from({ length: 24 }, (_, h) => {
      // The white channel peaks at 46. Other active channels have non-zero,
      // distinct values, so dropped/reordered channels change the expected rows.
      const channels = [2 * h, 23 - h, h + 1, h + 2, h + 3, h + 4];
      return [h, 0, ...channels.map((v, i) => i < count ? v : 0)];
    });
    expect((await api(page, '/api/config', { device: model, reconcile: true })).status).toBe(200);
    expect((await api(page, '/api/push', { schedule, manual: zero, mode: 'auto' })).status).toBe(200);
    await page.reload();
    await waitForSchedule(page);
    const { rows, white, blueEye } = channelPrefs(page, isMobile);
    await expect(rows).toHaveCount(count);
    if (isMobile) await page.locator('#lockBtn').click();
    await expect(white).toHaveValue('46');
    await white.press('ArrowLeft');
    await blueEye.click();
    await expect(white).toHaveValue('45');
    await expect(blueEye).toHaveClass(/\boff\b/);
    const previewPayloads = await page.evaluate(() => {
      manual = [80, 70, 30, 20, 10, 5];
      const context = {device:cfg.device, channels:DEVICES[cfg.device].channels, caps:channelBrightness,
        hidden:[...hiddenChannels], schedule:typeof scheduleBase === 'undefined' ? schedule : scheduleBase, alreadyScaled:false};
      return {
        persistedManual:buildManualPersisted(),
        manualPreview:window.K7UIExtensions.call('previewPayload', 'manual', manual, context),
        schedulePreview:window.K7UIExtensions.call('previewPayload', 'schedule', [46, 0, 24, 25, 26, 27], context),
      };
    });
    expect(previewPayloads.persistedManual[0]).toBe(36);
    expect(previewPayloads.persistedManual[1]).toBe(0);
    expect(previewPayloads.manualPreview.slice(0, count)).toEqual([36, 0, 7, 5, 3, 1].slice(0, count));
    expect(previewPayloads.schedulePreview.slice(0, count)).toEqual([45, 0, 24, 25, 26, 27].slice(0, count));
    const before = (await api(page, '/api/state')).data;
    expect(before.schedule).toEqual(schedule);

    // Check cross-layout reload in the same profile, before persisting a push.
    const other = await page.context().newPage();
    await other.goto(controller.url + (isMobile ? '/?view=desktop' : '/?view=mobile'));
    await waitForSchedule(other);
    const otherPrefs = channelPrefs(other, !isMobile);
    await expect(otherPrefs.white).toHaveValue('45');
    await expect(otherPrefs.blueEye).toHaveClass(/\boff\b/);
    await other.close();

    const independent = await browser.newContext();
    try {
      const fresh = await independent.newPage();
      await login(fresh, controller);
      const unsavedPrefs = channelPrefs(fresh, isMobile);
      await expect(unsavedPrefs.white).toHaveValue('46');
      await expect(unsavedPrefs.blueEye).not.toHaveClass(/\boff\b/);
    } finally {
      await independent.close();
    }

    const expected = schedule.map(([h, m, white, blue, ...others]) =>
      [h, m, Math.round(white * 45 / 46), 0, ...others]);
    const pushed = await responseFromAction(page, '/api/push', () => page.locator('#pushBtn').click());
    expect(pushed.status()).toBe(200);
    expect(pushed.request().postDataJSON().schedule).toEqual(expected);
    expect((await api(page, '/api/state')).data.schedule).toEqual(expected);
  });
}

test('offline output, protected mutations, bounded Preview and logout', async ({ page, controller }) => {
  await login(page, controller);
  const security = (await api(page, '/api/controller/status')).data.security;
  expect(security).toMatchObject({ mode: 'insecure-development', authentication_enabled: true });
  const master = (await api(page, '/api/master')).data.value;
  expect((await api(page, '/api/master', { value: master - 1 }, false)).status).toBe(403);
  expect((await api(page, '/api/master')).data.value).toBe(master);

  // A real failed read establishes disconnection even on an empty first-run schedule.
  expect((await api(page, '/api/lamp/read')).status).toBe(503);
  const output = (await api(page, '/api/output/status')).data;
  expect(output).toMatchObject({ connection: 'disconnected', unknown: true, actual_known: false, actual: null, acknowledged: false });
  await page.locator('#readBtn').click();
  await expect(page.locator('#nowBars .out-fail').first()).toBeVisible();
  if (output.clock_valid) {
    await expect(page.locator('#nowTitle')).toContainText(/lamp output unverified/i);
  } else {
    await expect(page.locator('#nowTitle')).toContainText(/output unavailable.*clock fault/i);
    await expect(page.locator('#nowBars .now-pct')).toHaveText(['—', '—', '—']);
  }
  await expect(page.locator('#nowBars .out-ok')).toHaveCount(0);
  expect((await api(page, '/health/ready')).data.status).toBe('ready');

  await page.locator('label:has(#modeToggle)').click();
  const response = await responseFromAction(page, '/api/preview', () => page.locator('#sliderRows input').first().press('ArrowRight'));
  expect(response.request().postDataJSON()).toMatchObject({ duration_ms: 10000 });
  expect(response.status()).toBe(400);
  expect((await response.json()).error).toMatch(/invalid/i);
  // Preview and timed effects require controller-managed output.
  for (const duration_ms of [undefined, 0, 1, 30000]) {
    expect((await api(page, '/api/preview', { channels: zero, duration_ms })).status).toBe(400);
  }
  for (const duration_ms of [-1, 30001]) {
    expect((await api(page, '/api/preview', { channels: zero, duration_ms })).status).toBe(400);
  }
  const stale = await api(page, '/api/preview/cancel', { generation: 1 });
  expect(stale).toEqual({ status: 200, data: { ok: true, cancelled: false } });
  await page.getByRole('button', { name: 'Cancel Preview' }).click();

  const logout = await responseFromAction(page, '/auth/logout', () => page.getByRole('button', { name: 'Log out' }).click());
  expect(logout.status()).toBe(200);
  await expect(page.getByRole('heading', { name: 'Sign in to the controller' })).toBeVisible();
  expect((await api(page, '/api/controller/status')).status).toBe(401);
  expect((await api(page, '/api/master', { value: master - 1 }, false)).status).toBe(401);
});

test('authentication bootstrap failure keeps the Docker UI fail-closed', async ({ page, controller }) => {
  await page.route('**/auth/csrf', route => route.fulfill({
    status: 503,
    contentType: 'application/json',
    body: JSON.stringify({error: 'temporary authentication service failure'}),
  }));
  await page.goto(controller.url);
  await expect(page.getByRole('heading', { name: 'Sign in to the controller' })).toBeVisible();
  await expect(page.locator('#dockerAuthError')).toContainText('Authentication setup failed (HTTP 503)');
  expect((await api(page, '/api/controller/status')).status).toBe(401);
  await expect(page.locator('#statusMsg')).not.toContainText(/AUTO/i);
});

test('mocked sent output remains pending and unverified', async ({ page, controller }) => {
  await page.route('**/api/output/status', route => route.fulfill({ json: {
    connection: 'connected', clock_valid: true, attempt_status: 'sent_unacknowledged',
    has_sent: true, has_target: true, target: [12, 4, 1, 0, 0, 0], sent: [11, 3, 0, 0, 0, 0],
    acknowledged: false, actual_known: false, actual: null, unknown: true,
  } }));
  await login(page, controller);
  const pending = page.locator('#nowBars .out-pending').first();
  await expect(pending).toBeVisible();
  await expect(pending).not.toHaveCSS('background-color', 'rgb(63, 185, 80)');
  await expect(page.locator('#nowBars .out-ok')).toHaveCount(0);
  await expect(page.locator('#nowTitle')).toContainText(/lamp output unverified/i);
  await expect(page.locator('#nowBars .now-pct').first()).toHaveText('12%');
});

test('enabled Lunar explains Native Auto and separates prediction from the last command', async ({ page, controller }) => {
  let managed = false;
  const attemptedAt = '2026-12-27T18:12:34Z';
  await page.route('**/api/controller/status', async route => {
    if (!(await route.request().headers()).cookie) return route.fulfill({ status: 401, json: {error: 'unauthorized'} });
    return route.fulfill({ json: {
      operation: {policy: managed ? 'controller' : 'native', intended_mode: 'auto', physical_mode: 'auto', configuration_sync: 'matches', restoration: 'none', autonomous_fallback: 'available'},
      lamp: {connection: 'connected'}, clock: {validity: 'valid'},
    } });
  });
  await page.route('**/api/lunar/status', route => route.fulfill({ json: {
    active: false, enabled: true, status_available: true, phase: 0.5, illumination: 100, phase_name: 'Full Moon',
    start: '18:30', end: '06:30', max_intensity: 15, day_threshold: 2,
  } }));
  await page.route('**/api/output/status', route => route.fulfill({ json: managed ? {
    connection: 'connected', clock_valid: true, attempt_status: 'sent_unacknowledged', last_attempt_at: attemptedAt,
    has_target: true, has_sent: true, target: [0, 12, 0, 0, 8, 0], sent: [0, 10, 0, 0, 7, 0],
    acknowledged: false, actual_known: false, actual: null, unknown: true,
  } : {
    connection: 'connected', clock_valid: true, attempt_status: 'not_attempted', last_attempt_at: null,
    has_target: true, has_sent: false, target: [0, 12, 0, 0, 8, 0], sent: null,
    acknowledged: false, actual_known: false, actual: null, unknown: true,
  } }));
  await login(page, controller);
  const status = page.locator('#lunarOutputStatus');
  await expect(status).toContainText('lamp is following its Native Auto schedule');
  await expect(status).toContainText('Moonlight is calculated only');
  await expect(status).toContainText('Predicted target (not measured):');
  await expect(status).toContainText('Last attempted command: No command attempted');
  await expect(status).toContainText('Physical lamp brightness is not measured');
  const effective = page.locator('#chartEffectiveBtn');
  if (await page.locator('#chartTitle').count() && await effective.count()) {
    await effective.click();
    await expect(page.locator('#chartTitle')).toContainText(/predicted .*output/i);
  }

  managed = true;
  await page.evaluate(() => window.K7UIExtensions.call('refreshControllerStatus'));
  await expect(status).not.toContainText('Moonlight is calculated only');
  await expect(status).toContainText('sent, unacknowledged');
  await expect(status).toContainText('Royal Blue 10%');
  const formattedAttempt = await page.evaluate(value => new Date(value).toLocaleString(), attemptedAt);
  await expect(status).toContainText(formattedAttempt);
});

for (const timing of ['after', 'before']) {
  test('Cancel Preview ' + timing + ' mocked lease arrival sends the exact generation', async ({ page, controller }) => {
    await login(page, controller);
    const cancelButton = page.getByRole('button', { name: 'Cancel Preview' });
    const expires = '2030-01-01T10:00:10Z';
    await page.route('**/api/preview', async route => {
      // Cancel while the response is in flight to exercise stale response handling.
      if (timing === 'before') await cancelButton.click();
      await route.fulfill({ json: { ok: true, preview: { generation: 73, expires_at: expires } } });
    }, { times: 1 });
    await page.locator('label:has(#modeToggle)').click();
    const cancel = await responseFromAction(page, '/api/preview/cancel', async () => {
      const preview = await responseFromAction(page, '/api/preview',
        () => page.locator('#sliderRows input').first().press('ArrowRight'));
      expect(preview.request().postDataJSON().duration_ms).toBe(10000);
      expect(await preview.json()).toEqual({ ok: true, preview: { generation: 73, expires_at: expires } });
      if (timing === 'after') await cancelButton.click();
    });
    expect(cancel.request().postDataJSON()).toEqual({ generation: 73 });
    // The real offline controller has never issued the mocked lease.
    expect(cancel.status()).toBe(200);
    expect(await cancel.json()).toEqual({ ok: true, cancelled: false });
  });
}

test('Feed and Maintenance remain unavailable in native-first mode', async ({ page, controller }) => {
  await login(page, controller);
  await expect(page.locator('#operationPolicyStatus')).toContainText('Managed effects: unavailable (native-first operation)');
  for (const kind of ['feed', 'maintenance']) {
    const sub = page.locator('#' + kind + 'Sub');
    expect((await api(page, '/api/' + kind + '/start', { duration: 1, intensity: 2 })).status).toBe(400);
    await expect(sub).toHaveText(/^(Off|Inactive)$/);
    expect((await api(page, '/api/' + kind + '/status')).data.active).toBe(false);
  }
});

test('controller save and physical schedule actions are separate', async ({ page, controller }) => {
  await login(page, controller);
  const read = page.getByRole('button', { name: 'Read lamp schedule', exact: true });
  const write = page.getByRole('button', { name: 'Write saved schedule to lamp', exact: true });
  await expect(read).toBeVisible();
  await expect(write).toBeVisible();
  const response = page.waitForResponse(r => new URL(r.url()).pathname === '/api/lamp/schedule');
  await read.click();
  const unavailable = await response;
  expect(unavailable.status()).toBe(503);
  expect((await unavailable.json()).error).toMatch(/unavailable/i);
});

test('native control is the default and managed effects require opt-in', async ({ page, controller }) => {
  await login(page, controller, false);
  await expect(page.getByLabel('Lamp output control')).toHaveValue('native');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Controller-managed output: off');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Last READ_ALL mode: unknown');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Native Auto: not verified');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Managed effects: unavailable (native-first operation)');
  expect((await api(page, '/api/feed/start', {duration: 1, intensity: 10})).status).toBe(400);
  page.once('dialog', dialog => dialog.accept());
  await page.getByLabel('Lamp output control').selectOption('controller');
  await expect(page.locator('#operationPolicyError')).not.toBeEmpty();
  await expect(page.getByLabel('Lamp output control')).toHaveValue('native');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Managed effects: unavailable (native-first operation)');
});

test('native-first disables Lunar start and explains the required output policy', async ({ page, controller }) => {
  await login(page, controller, false);
  const lunar = page.locator('#lunarBtn');
  await expect(lunar).toBeDisabled();
  await expect(lunar).toHaveAttribute('title', /Switch Lamp output control to Controller-managed output/);
});

test('operation panel distinguishes effects, pending restoration and READ_ALL Auto', async ({ page, controller }) => {
  await login(page, controller, false);
  let mockStatus = {
    operation: {policy: 'controller', intended_mode: 'manual', physical_mode: 'manual', configuration_sync: 'different', restoration: 'controller_reconciliation', autonomous_fallback: 'unavailable', override: 'feed', remaining_seconds: 60},
    lamp: {connection: 'connected'},
    clock: {validity: 'valid'},
  };
  await page.route('**/api/controller/status', route => route.fulfill({
    status: 200, contentType: 'application/json', body: JSON.stringify(mockStatus),
  }));
  await page.evaluate(() => refreshOperationPolicy());
  await expect(page.locator('#operationPolicyStatus')).toContainText('Active effects: Feed (60 s remaining)');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Managed effects: available while controller and lamp remain connected');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Native Auto: not verified');

  mockStatus = {
    ...mockStatus,
    operation: {...mockStatus.operation, policy: 'native', intended_mode: 'auto', physical_mode: 'auto', configuration_sync: 'matches', restoration: 'none', autonomous_fallback: 'available', override: ''},
  };
  const savedManual = await page.evaluate(() => {
    manual = [1, 10, 10, 6, 10, 1];
    cfg.device = 'k7pro';
    document.getElementById('deviceSel').value = 'k7pro';
    if (typeof renderSliders === 'function') renderSliders();
    else buildSliders();
    document.getElementById('manualPanel').style.display = 'block';
    return Array.from(document.querySelectorAll('#sliderRows input[type="range"]'), input => Number(input.value));
  });
  expect(savedManual).toEqual([1, 10, 10, 6, 10, 1]);
  await page.evaluate(() => refreshOperationPolicy());
  await expect(page.locator('#operationPolicyStatus')).toContainText('Native Auto: verified for active mode and schedule');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Configuration: Physical Auto and schedule match');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Saved manual preferences: retained independently');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Active effects: none');
  await expect(page.locator('#operationPolicyStatus')).toContainText('Restoration: None');
  await expect(page.locator('#nativeRestorePanel')).toBeHidden();

  mockStatus = {
    ...mockStatus,
    operation: {...mockStatus.operation, restoration: 'restoration_pending', physical_mode: 'manual', configuration_sync: 'different'},
  };
  await page.evaluate(() => refreshOperationPolicy());
  await expect(page.locator('#operationPolicyStatus')).toContainText('Restoration: Physical Auto restoration pending');
  await expect(page.locator('#nativeRestorePanel')).toBeVisible();
  await expect(page.getByRole('button', {name: 'Restore lamp to native Auto'})).toBeVisible();
});

test('shared UI keeps its platform path when no extension is registered', async ({ page, controller }) => {
  await page.route('**/static/docker-ui.js', route => route.fulfill({
    status: 200, contentType: 'text/javascript', body: '',
  }));
  await page.route('**/static/docker-ui.css', route => route.fulfill({
    status: 200, contentType: 'text/css', body: '',
  }));
  // The native hosts provide chart support outside the shared page. Model that
  // host-provided global so this smoke checks the shared extension fallback.
  await page.addInitScript(() => {
    if (typeof Chart !== 'undefined') return;
    class NativeChartStub {
      constructor(_context, config = {}) {
        this.data = config.data || {};
        this.options = config.options || {};
      }
      static register() {}
      update() {}
      destroy() {}
      resize() {}
      getDatasetMeta() { return { data: [] }; }
    }
    NativeChartStub.defaults = { font: {} };
    window.Chart = NativeChartStub;
  });

  await page.goto(controller.url);
  await expect(page.locator('#statusMsg')).toBeVisible();
  expect(await page.evaluate(() => window.K7UIExtensions.has('initialize'))).toBe(false);
  expect(await page.evaluate(() => window.K7UIExtensions.call('initialize'))).toBeUndefined();
  await expect(page.locator('#authDialog')).toHaveCount(0);
  await expect(page.locator('#operationPolicyPanel')).toHaveCount(0);
});

async function openWithoutExtension(page, controller) {
  await page.route('**/static/docker-ui.js', route => route.fulfill({
    status: 200, contentType: 'text/javascript', body: '',
  }));
  await page.route('**/static/docker-ui.css', route => route.fulfill({
    status: 200, contentType: 'text/css', body: '',
  }));
  await page.addInitScript(() => {
    if (typeof Chart !== 'undefined') return;
    class NativeChartStub {
      constructor(_context, config = {}) { this.data = config.data || {}; this.options = config.options || {}; }
      static register() {}
      update() {}
      destroy() {}
      resize() {}
      getDatasetMeta() { return { data: [] }; }
    }
    NativeChartStub.defaults = { font: {} };
    window.Chart = NativeChartStub;
  });
  await page.goto(controller.url);
  await expect(page.locator('#statusMsg')).toBeVisible();
}

test('native fallback preserves capability, output, schedule, Preview and restoration behavior', async ({ page, controller, isMobile }) => {
  await openWithoutExtension(page, controller);
  const result = await page.evaluate(async () => {
    const calls = [];
    api = async (method, url, body) => { calls.push({method, url, body}); return {}; };
    const nativeApi = api;
    api = async () => { throw new Error('offline'); };
    await loadCapabilities();
    const capabilities = {platform:platformInfo.platform, logs:cap('logs'), physicalSchedule:cap('physical_schedule'), outputStatus:cap('output_status')};
    api = nativeApi;

    cfg.device = 'k7mini';
    const channels = DEVICES[cfg.device].channels;
    channelBrightness[channels[0]] = 50;
    scheduleBase = Array.from({length:24}, (_, hour) => [hour, 0, 100, 100, 100, 0, 0, 0]);
    schedule = scheduleBase.map(row => [...row]);
    manual = [80, 70, 60, 0, 0, 0];
    const manualOutput = buildManualPersisted();
    const scheduleOutput = buildPushBase()[0];
    await sendPreviewLease(manual, 'manual');
    const manualPreview = calls.at(-1);
    await sendPlayPreviewMins(0);
    const schedulePreview = calls.at(-1);
    stopPlayDay();
    await new Promise(resolve => setTimeout(resolve, 0));
    return {capabilities, manualOutput, scheduleOutput, manualPreview, schedulePreview,
      restored: calls.some(call => call.url === '/api/push')};
  });
  expect(result.capabilities).toEqual({platform:'esp32', logs:true, physicalSchedule:true, outputStatus:true});
  expect(result.manualOutput[0]).toBe(80);
  expect(result.scheduleOutput[2]).toBe(50);
  expect(result.manualPreview.body.channels[0]).toBe(80);
  expect(result.schedulePreview.body.channels[0]).toBe(isMobile ? 50 : 100);
  if (await page.locator('#chanCaps').count()) await expect(page.locator('.visibility-toggle')).toHaveCount(0);
  expect(result.restored).toBe(true);
});

test('native fallback retains timed-mode countdowns and device/profile workflows', async ({ page, controller, isMobile }) => {
  await openWithoutExtension(page, controller);
  const result = await page.evaluate(async (isMobile) => {
    const calls = [];
    api = async (method, url, body) => { calls.push({method, url, body}); return {}; };
    setFeedBtn(false);
    document.getElementById('feedDuration').value = '1';
    await toggleFeed();
    const feed = {remaining:feedRemaining, interval:feedCountdownInterval};

    setMaintenanceBtn(false);
    document.getElementById('maintenanceDuration').value = '1';
    await toggleMaintenance();
    const maintenance = {remaining:maintenanceRemaining, interval:maintenanceCountdownInterval, feedRemaining};

    document.getElementById('deviceSel').value = 'k7pro';
    await onDeviceChange();
    const selectedDevice = cfg.device;
    savedProfiles = {legacy:{device:'k7mini', scheduleBase:Array.from({length:24}, (_, hour) => [hour,0,10,20,30,0,0,0]), manual:[11,12,13,0,0,0]}};
    const preset = document.getElementById('presetSel');
    const option = document.createElement('option');
    option.value = isMobile ? 'profile:legacy' : 'saved:legacy';
    option.textContent = 'Legacy profile';
    preset.append(option);
    preset.value = option.value;
    onPresetChange();
    return {feed, maintenance, selectedDevice, loadedManual:manual[0], calls};
  }, isMobile);
  expect(result.feed.remaining).toBe(60);
  expect(result.feed.interval).not.toBeNull();
  expect(result.maintenance.remaining).toBe(60);
  expect(result.maintenance.interval).not.toBeNull();
  expect(result.maintenance.feedRemaining).toBe(0);
  expect(result.selectedDevice).toBe('k7pro');
  expect(result.loadedManual).toBe(11);
  expect(result.calls.some(call => call.url === '/api/config')).toBe(true);
});

test('native Auto ramp confirms schedule writes and shows recovery before stop', async ({page, controller}) => {
  await login(page, controller);
  const saved = (await api(page, '/api/state')).data;
  const revisions = {saved_digest:'a'.repeat(64), physical_digest:'b'.repeat(64)};
  const starts = [];
  let running = false;
  await page.route('**/api/lamp/schedule', route => route.fulfill({json:{saved, physical:{...saved, mode:'auto'}, ...revisions}}));
  await page.route('**/api/ramp/status', route => route.fulfill({json:{
    interval_minutes:2, native_auto:running, active:false, temporary_hour:0, pending_hour:1, recovery_pending:running
  }}));
  await page.route('**/api/ramp/start', route => {
    starts.push(route.request().postDataJSON());
    running = true;
    return route.fulfill({json:{native_auto:true}});
  });
  await page.route('**/api/ramp/stop', route => {
    running = false;
    return route.fulfill({json:{native_auto:false}});
  });
  const button = page.locator('#nativeRampButton');
  await expect(button).toBeVisible();
  page.once('dialog', dialog => dialog.dismiss());
  await button.click();
  await expect(button).toBeEnabled();
  expect(starts).toHaveLength(0);
  page.once('dialog', dialog => dialog.accept());
  await button.click();
  await expect(button).toHaveText('Stop & restore Auto');
  expect(starts).toEqual([{...revisions, mode:'native_auto', consent:true, confirm_utc_clock_write:true}]);
  await expect(page.locator('#nativeRampStatus')).toContainText('Temporary row: 00:00 UTC');
  await expect(page.locator('#nativeRampStatus')).toContainText('Recovery pending');
  await expect(page.locator('#rampInterval')).toBeDisabled();
  await expect(page.locator('#operationPolicy')).toBeDisabled();
  await button.click();
  await expect(button).toHaveText('Start native Auto ramp');
  await expect(page.locator('#rampInterval')).toBeEnabled();
});

test('Smooth Ramp interval persists independently of output control', async ({page, controller}) => {
  await login(page, controller);
  const interval = page.getByLabel('Smooth Ramp interval');
  await expect(interval).toHaveValue('2');
  await expect(interval.locator('option')).toHaveText(['2 min', '5 min', '10 min', '15 min']);
  const response = await responseFromAction(page, '/api/config', () => interval.selectOption('10'));
  expect(response.ok()).toBe(true);
  await expect(interval).toBeEnabled();
  await page.reload();
  await expect(interval).toHaveValue('10');
  await expect(page.locator('#rampConsentBody')).toContainText('every 10 minutes');
  expect((await api(page, '/api/config', {ramp_interval_minutes:3})).status).toBe(400);
  expect((await api(page, '/api/ramp/status')).data).toMatchObject({interval_minutes:10, active:false, consent:false});
  await expect(page.locator('#rampBtn')).toBeDisabled();
});

test('official schedule import requires confirmation and only sends reviewed revisions', async ({page, controller}) => {
  await login(page, controller);
  const saved = (await api(page, '/api/state')).data;
  const physical = structuredClone(saved);
  physical.schedule[12][2] = (saved.schedule[12][2] + 1) % 101;
  const revisions = {saved_digest:'a'.repeat(64), physical_digest:'b'.repeat(64)};
  await page.route('**/api/lamp/schedule', route => route.fulfill({json:{saved, physical, schedule_known:true, ...revisions}}));
  const posts = [];
  await page.route('**/api/lamp/schedule/import', route => {
    posts.push(route.request().postDataJSON());
    return route.fulfill({json:{ok:true}});
  });
  const button = page.locator('#importLampSchedule');
  await expect(page.locator('#rampBtn')).toBeDisabled();
  page.once('dialog', dialog => dialog.dismiss());
  await button.click();
  await expect(button).toBeEnabled();
  expect(posts).toHaveLength(0);
  page.once('dialog', dialog => dialog.accept());
  await button.click();
  await expect(page.locator('#operationPolicyError')).toContainText('Imported the lamp schedule');
  expect(posts).toEqual([revisions]);
});

test('reef daylight previews twelve months without enabling or changing the saved curve', async ({page, controller}) => {
  await login(page, controller);
  const original = Array.from({length:24}, (_, h) => [h, 0, h > 8 && h < 16 ? 50 : 0, 0, 0, 0, 0, 0]);
  expect((await api(page, '/api/push', {schedule:original, manual:zero, mode:'auto'})).status).toBe(200);
  await page.locator('#reefOpen').click();
  const dialog = page.locator('#reefDialog');
  await expect(dialog.locator('tbody tr')).toHaveCount(12);
  await expect(dialog.locator('tbody tr').first()).toContainText('10:00*');
  await expect(dialog.locator('tbody tr').first()).toContainText('125%');
  await expect(dialog.getByLabel('Solar noon')).toHaveValue('14:30');
  await dialog.getByLabel('Reef site').selectOption('Hawaii');
  await dialog.getByLabel('Compensate relative dose').check();
  await expect(dialog.getByLabel('IANA time zone')).toHaveValue('Pacific/Honolulu');
  await expect(dialog.locator('#reefSave')).toBeDisabled();
  await dialog.getByRole('button',{name:'Preview 12 months'}).click();
  await expect(dialog.locator('tbody')).toBeVisible();
  await expect(dialog.locator('tbody tr').first()).toContainText('100%');
  expect(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true);
  expect((await api(page,'/api/reef/status')).data.reef.site).toBe('Great Barrier Reef');
  await dialog.locator('#reefSave').click();
  await expect(dialog).not.toBeVisible();
  const saved = (await api(page,'/api/reef/status')).data;
  expect(saved.reef.site).toBe('Hawaii');
  expect(saved.daylight.enabled).toBe(false);
  expect((await api(page,'/api/state')).data.schedule).toEqual(original);
});

test('astronomical lunar timing and calendar persist across reloads', async ({page, controller}) => {
  await login(page,controller);
  const open = async () => {
    const toggle=page.locator('#lunarCfgBtn, .fx-card:has(#lunarSettings) .fx-set-toggle');
    await toggle.click();
    await page.locator('#moonOptions').click();
    await expect(page.locator('#moonDialog')).toBeVisible();
  };
  await page.route('**/api/lunar/calendar', route => route.fulfill({ json: {
    timezone:'Europe/Lisbon', days:Array.from({length:30},(_,i)=>({
      date:'2026-01-'+String(i+1).padStart(2,'0'), phase:'Full Moon',illumination:99,
      rise:'18:12',set:'07:20',darkness:'01:00–05:00',peak:15,windows:i?['20:00–24:00']:[]
    }))
  }}));
  await open();
  await page.locator('#moonMode').check();
  await page.locator('#moonScale').check();
  await page.getByRole('button',{name:'Save timing'}).click();
  await expect(page.locator('#moonDays article')).toHaveCount(30);
  await expect(page.locator('#moonDays article').first()).toContainText('No moonlight');
  await page.reload();
  await waitForSchedule(page);
  await open();
  await expect(page.locator('#moonScale')).toBeChecked();
  await expect(page.locator('#moonDays article').last()).toContainText('20:00–24:00');
});

test('Effective Today plots minute predictions, events and darkness without editing the saved curve', async ({page,controller}) => {
  await login(page,controller);
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  const points = Array.from({length:1440}, (_,i) => i >= 480 && i < 1260 ? [17,50,50,39,50,11] :
    [0,i<57 || i>=1275 ? 2 : 0,0,0,0,0]);
  const events = ['Moonset','Sunrise','Moonrise','Sunset'].map((name,i) => ({name,minute:[386,475,1226,1264][i]}));
  let unavailable = false;
  await page.route('**/api/schedule/forecast', route => {
    expect(route.request().method()).toBe('GET');
    return unavailable ? route.fulfill({status:503,json:{error:'Clock unavailable'}}) :
      route.fulfill({json:{points,events,device:'k7pro',managed:true,now:615,timezone:'Europe/Lisbon',
        start:'2026-12-23T00:00:00Z',darkness:[[60,300]]}});
  });
  const original = (await api(page,'/api/state')).data.schedule;
  await page.locator('#chartEffectiveBtn').click();
  await expect(page.locator('#forecastChart')).toBeVisible();
  await expect(page.locator('#schedChart')).toBeHidden();
  await expect(page.getByText(/Predicted lamp output/i).first()).toBeVisible();
  await expect(page.getByText(/PC bridge pushes hourly/i)).toHaveCount(0);
  await expect(page.locator('#forecastEvents span')).toHaveText(['Moonset 06:26','Sunrise 07:55','Moonrise 20:26','Sunset 21:04','Lunar dark 01:00–05:00']);
  const view = await page.evaluate(() => {
    const chart = Chart.getChart('forecastChart');
    const blue = chart.data.datasets[1];
    return {curve:blue.data.slice(0,1440),tension:blue.tension,stepped:blue.stepped,
      label:chart.data.labels[1275],tooltip:chart.options.plugins.tooltip.callbacks.label({dataset:blue,parsed:{y:blue.data[1275]}})};
  });
  expect(view).toEqual({curve:points.map(p=>p[1]),tension:0,stepped:'before',label:'21:15',tooltip:'Royal Blue 2%'});
  await page.locator('#chartBaseBtn').click();
  await expect(page.locator('#schedChart')).toBeVisible();
  await expect(page.locator('#forecast')).toBeHidden();
  unavailable = true;
  await page.locator('#chartEffectiveBtn').click();
  await expect(page.locator('#forecastInfo')).toContainText('Prediction unavailable');
  await expect(page.locator('#forecastChart')).toBeHidden();
  expect((await api(page,'/api/state')).data.schedule).toEqual(original);
  expect(errors).toEqual([]);
});
