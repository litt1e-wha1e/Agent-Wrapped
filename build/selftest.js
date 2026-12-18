;(async function () {
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
  const one = (q) => document.querySelector(q),
    all = (q) => Array.from(document.querySelectorAll(q))
  const check = (ok, msg) => {
    if (!ok) throw new Error(msg)
  }
  const wait = async (fn, msg) => {
    for (let i = 0; i < 150; i++) {
      if (fn()) return
      await sleep(65)
    }
    throw new Error(msg)
  }
  const values = () =>
    all('.statsRow .big')
      .map((el) => el.textContent)
      .join('/')
  try {
    await wait(() => one('aside') && !one('.syncLine'), 'startup')
    const api = window.go.main.App
    const snap = await api.Read()
    check(snap.events.length === 6, 'native read')
    check(!JSON.stringify(snap).includes('你好，朋友'), 'raw text leaked')
    document.documentElement.dataset.motion = 'off'
    one('[aria-label="选择时间范围"]').click()
    await wait(() => one('[role="menuitem"]'), 'calendar')
    all('[role="menuitem"]')
      .find((x) => x.textContent === '全部时间')
      .click()
    await wait(() => values() === '2/5/9/131', 'date totals')
    check((await api.LiveStatus()).state === 'live', 'native subscription')
    // Keep the test window hidden while exercising the foreground event path.
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => false })
    document.dispatchEvent(new Event('visibilitychange'))
    window.runtime.EventsEmit('aw:test-codex')
    await wait(() => values() === '3/7/12/131', 'live Codex totals')
    const delta = await api.Changes(snap.updated)
    check(delta.keep === 6 && delta.snapshot.events.length === 2, 'compact tail')
    window.runtime.EventsEmit('aw:test-anti')
    await wait(() => values() === '4/9/14/141', 'live Antigravity totals')
    window.runtime.EventsEmit('aw:test-channels')
    await wait(() => values() === '7/16/26/280', 'new desktop and CLI files ' + values())
    window.runtime.EventsEmit('aw:test-claude')
    await wait(() => values() === '8/18/29/288', 'live Claude CLI totals')
    const filter = async (channel, totals) => {
      one('[aria-label="选择客户端"]').click()
      await wait(() => one('[role="menuitem"]'), 'source selector')
      all('[role="menuitem"]').find((x) => x.textContent === channel).click()
      await wait(() => values() === totals, channel + ' filter totals')
    }
    await filter('全部 CLI', '3/7/12/139')
    await filter('全部桌面端', '5/11/17/149')
    await filter('Claude Code CLI', '1/2/3/8')
    await filter('Claude Code 桌面端', '1/2/3/8')
    await filter('Antigravity CLI', '1/2/3/8')
    await filter('Codex CLI', '1/3/6/123')
    await filter('Codex 桌面端', '2/5/9/123')
    const nav = all('.navItem')
    for (let i = 1; i < nav.length; i++) {
      nav[i].click()
      const tests = ['', 'table', '.squares', '.cloud', '.badge', 'canvas', '.sourceRow']
      await wait(() => one(tests[i]), 'page ' + i)
      if (i === 1) {
        one('.expandModel').click()
        await wait(() => one('.moreRow')?.textContent.includes('Prompt'), 'model details')
        one('[aria-label="趋势模型"]').click()
        await wait(() => all('[role=menuitem]').length > 1, 'trend selector')
        all('[role=menuitem]')[1].click()
        await wait(() => all('.legend button').length === 1, 'single series')
      }
      if (i === 5) {
        await wait(() => one('canvas').width === 1080, 'poster')
        const poster = one('canvas').toDataURL('image/png')
        check(poster.length > 10000, 'empty poster')
        one('[aria-label="隐藏模型名称"]').click()
        await wait(
          () =>
            one('[aria-label="隐藏模型名称"]').getAttribute('aria-checked') === 'true' && !one('.save').disabled,
          'private poster',
        )
        check(poster !== one('canvas').toDataURL('image/png'), 'identical private poster')
      }
    }
    const tray = one('button[aria-label="关闭到托盘"],button[aria-label="关闭到菜单栏"]')
    tray.click()
    await wait(() => tray.getAttribute('aria-checked') === 'true', 'preference')
    check((await api.Read()).settings.tray, 'saved preference')
    tray.click()
    await wait(() => tray.getAttribute('aria-checked') === 'false', 'revert preference')
    const cached = await api.Scan(false)
    check(
      cached.sources.length === 3 && cached.sources.every((s) => s.cached === s.files && s.files > 0) && cached.sources.find((s) => s.name === 'Claude Code').sessions === 1,
      'cache',
    )
    check((await api.Clear()).events.length === 0, 'clear')
    check((await api.LiveStatus()).state === 'paused', 'clear pauses watcher')
    check((await api.Scan(false)).events.length === 23, 'rebuild')
    check((await api.LiveStatus()).state === 'live', 'resume after manual scan')
    window.runtime.EventsEmit('aw:self-test', 'PASS')
  } catch (err) {
    window.runtime.EventsEmit('aw:self-test', 'FAIL ' + String(err.message).slice(0, 140))
  }
})()
