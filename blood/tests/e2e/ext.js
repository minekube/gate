// node ext.js EXT_BINARY BASEPORT [VERSION...] : tests/ext, which uses every hook and action, with two scripted servers
const mc = require('minecraft-protocol'); const { spawn } = require('child_process')
const [bin, base] = [process.argv[2], +process.argv[3]]
const ALL = ['1.7', '1.8.8', '1.9.4', '1.12.2', '1.13.2', '1.16.5', '1.18.2', '1.19', '1.19.2', '1.19.3', '1.19.4', '1.20.1', '1.20.2', '1.20.4', '1.20.6', '1.21.3', '1.21.4', '1.21.5', '1.21.8', '1.21.11', '26.1']
const versions = process.argv.length > 4 ? process.argv.slice(4) : ALL
const sleep = ms => new Promise(r => setTimeout(r, ms))
const BAR = '00000000-0000-0001-0000-000000000001', LINE = '00000000-0000-0001-0000-000000000002'
async function one (version, base) {
  const data = require('minecraft-data')(version); const v = x => data.isNewerOrEqualTo(x)
  let out = ''; const log = []; const clients = []
  const proc = spawn(bin, [String(base)]); proc.stderr.on('data', d => { out += d }); let gone = false; proc.on('exit', () => { gone = true })
  const until = async (what, f, ms = 7000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) throw new Error('timeout: ' + what); await sleep(15) } log.push(what) }
  const never = async (what, f) => { await sleep(150); if (f()) throw new Error('unexpected: ' + what); log.push('no ' + what) }
  const servers = []
  const server = (name, port, id) => {
    const s = mc.createServer({ 'online-mode': false, port, host: '127.0.0.1', version, registryCodec: data.registryCodec || data.loginPacket?.dimensionCodec, hideErrors: true }); servers.push(s)
    s.got = []; s.hosts = []; s.names = []; s.asked = []
    // Two questions to the proxy before the login goes on.
    s.on('connection', c => {
      c.on('set_protocol', d => s.hosts.push(d.serverHost)); c.on('error', () => {})
      if (!v('1.13')) return
      const emit = c.emit; let start, answers = 0
      c.emit = function (n, ...a) {
        if (n !== 'login_start' || start) return emit.call(c, n, ...a)
        start = a; c.write('login_plugin_request', { messageId: 77, channel: 'ext:server', data: Buffer.from('from ') }); c.write('login_plugin_request', { messageId: 78, channel: 'ext:unknown', data: Buffer.from('x') })
      }
      c.on('login_plugin_response', d => { s.asked.push(d); if (++answers === 2) emit.call(c, 'login_start', ...start) })
    })
    s.on('login', c => { s.names.push(c.username); c.on('packet', (d, m) => s.got.push([m.name, d])) })
    s.on('playerJoin', c => {
      if (s.full) { c.end('full'); return }
      s.last = c
      c.write('login', { gameMode: 0, dimension: 0, difficulty: 1, levelType: 'default', ...data.loginPacket, enforceSecureChat: false, entityId: id, hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10, reducedDebugInfo: false, enableRespawnScreen: true, isDebug: false, isFlat: false })
    })
    s.seen = (...names) => s.got.filter(([n]) => names.includes(n)).map(([, d]) => d)
    s.has = (text, ...names) => s.seen(...names).some(d => JSON.stringify(d).includes(text))
    return s
  }
  const join = (username, host = 'alias.test') => {
    const c = mc.createClient({ host: '127.0.0.1', port: base, version, username, auth: 'offline', fakeHost: host, brand: 'mine' }); clients.push(c)
    c.got = []; c.why = ''; c.over = false
    c.on('packet', (d, m) => { c.got.push([m.name, d]); if (/disconnect/.test(m.name)) c.why += JSON.stringify(d) })
    c.on('error', e => { c.why += e.stack }); c.on('end', () => { c.over = true })
    c.seen = (...names) => c.got.filter(([n]) => names.includes(n)).map(([, d]) => d)
    c.has = (text, ...names) => c.seen(...names).some(d => JSON.stringify(d).includes(text))
    return c
  }
  const CHAT = ['chat', 'system_chat'], TITLES = ['title', 'set_title_subtitle'], SAID = ['chat', 'chat_message'], RAN = ['chat', 'chat_command', 'chat_command_signed']
  const chan = s => v('1.13') ? s : s.slice(0, 20); const raw = d => String(d.data)
  try {
    const lobby = server('lobby', base + 1, 11), game = server('game', base + 2, 300)
    await until('ready', () => out.includes('ready on 127.0.0.1:' + base) && out.includes('servers in: lobby game, out: '))
    // the server list
    const st = await new Promise((resolve, reject) => mc.ping({ host: '127.0.0.1', port: base, version, fakeHost: 'x' }, (e, r) => e ? reject(e) : resolve(r)))
    if (!JSON.stringify(st.description).includes(`hello 127.0.0.1 ${data.version.version}`) || st.players?.sample?.[0].name !== 'Somebody') throw new Error('status ' + JSON.stringify(st).slice(0, 300))
    // logins that end early
    const nobody = join('Nobody', 'nobody.test'); await until('hung up', () => nobody.over); if (nobody.why.includes('reason')) throw new Error('told ' + nobody.why)
    const asked = join('Asked'); if (v('1.13')) { asked.removeAllListeners('login_plugin_request'); asked.on('login_plugin_request', d => asked.write('login_plugin_response', { messageId: d.messageId, data: Buffer.from('it is me') })) }
    if (v('1.13')) await until('mod answered', () => out.includes('answered it is me') && lobby.names.includes('Asked'))
    else await until('no mod', () => asked.why.includes('no mod for ext:question'))
    asked.end()
    // the player
    const c = join('Tester'); await until('joined', () => c.seen('login').length === 1 && lobby.names.includes('Renamed'))
    if (c.username !== 'Renamed') throw new Error('client is ' + c.username)
    if (lobby.hosts.at(-1) !== 'real.test+lobby') throw new Error('host ' + lobby.hosts.at(-1))
    if (v('1.13')) await until('login message', () => lobby.asked.some(d => d.messageId === 77 && d.data?.toString() === 'from lobby') && lobby.asked.some(d => d.messageId === 78 && !d.data?.length))
    const run = s => c.chat('/do ' + s)
    run('who'); await until('who', () => c.has(`Renamed real.test 127.0.0.1 ${data.version.version}`, ...CHAT))
    if (!v('1.20.2')) c.write('settings', { locale: 'en_us', viewDistance: 8, chatFlags: 0, chatColors: true, difficulty: 1, showCape: true, skinParts: 127, mainHand: 1, disableTextFiltering: false, enableTextFiltering: false, enableServerListing: true })
    await until('settings', () => out.includes('changed settings en'))
    // plugin messages
    c.write('custom_payload', { channel: v('1.13') ? 'minecraft:register' : 'REGISTER', data: Buffer.from('my:own\0my:other') }); await until('registered', () => out.includes('changed in my:own my:other'))
    c.write('custom_payload', { channel: v('1.13') ? 'minecraft:unregister' : 'UNREGISTER', data: Buffer.from('my:other') }); await until('unregistered', () => out.includes('changed out my:other'))
    await until('told the channels', () => c.seen('custom_payload').some(d => /^(minecraft:)?register$/i.test(d.channel) && raw(d) === 'ext:chan'))
    const msgs = (l, ch) => l.seen('custom_payload').filter(d => d.channel === ch).map(raw).join()
    for (const t of ['drop', 'a']) { c.write('custom_payload', { channel: 'ext:chan', data: Buffer.from(t) }); lobby.last.write('custom_payload', { channel: 'ext:chan', data: Buffer.from(t) }) }
    await until('messages edited', () => msgs(lobby, 'ext:chan') === 'aSide.Client' && msgs(c, 'ext:chan') === 'aSide.Server')
    run('client'); run('server'); run('raw'); await until('own messages', () => msgs(c, 'ext:own') === 'to client' && msgs(lobby, 'ext:own') === 'to server' && msgs(c, 'ext:raw') === 'raw')
    // chat
    c.chat('old'); c.chat('/old'); c.chat('/glist'); run('say'); run('command')
    await until('lines changed', () => lobby.has('new', ...SAID) && lobby.has('glist', ...RAN) && lobby.has('said by the proxy', ...SAID) && lobby.has('run by the proxy', ...RAN) && lobby.seen(...RAN).some(d => /^\/?new$/.test(d.command ?? d.message)))
    if (lobby.has('old', ...SAID, ...RAN)) throw new Error('old line got through')
    // boss bars
    const bars = () => c.seen('boss_bar').filter(d => d.entityUUID === BAR).map(d => d.action).join()
    if (v('1.9')) {
      run('bar'); run('more'); await until('bar', () => bars() === '0,2')
      const b = c.seen('boss_bar'); if (b[0].health !== 0.5 || b[0].color !== 2 || b[0].dividers !== 1 || b[1].health !== 0.75 || !JSON.stringify(b[0].title).includes('a bar')) throw new Error(JSON.stringify(b))
    }
    // sounds
    if (v('1.19.3')) {
      run('sound'); run('silence'); await until('sound', () => c.seen('entity_sound_effect').length && c.seen('stop_sound').length)
      const s = c.seen('entity_sound_effect')[0], q = c.seen('stop_sound')[0]
      if (s.entityId !== 11 || !JSON.stringify(s).includes('entity.player.levelup') || !/^(7|player)$/.test(s.soundCategory) || q.source !== 7) throw new Error('sound ' + JSON.stringify([s, q]))
    }
    // tab list
    const LIST = ['player_info'], entries = () => c.seen(...LIST).flatMap(d => d.data ?? [d]).filter(e => (e.uuid ?? e.UUID) === LINE || e.playerName === 'a line')
    run('entry'); await until('entry', () => entries().some(e => JSON.stringify(e).includes('a line') && (e.latency ?? e.ping) === 42))
    if (v('1.21.2') && !entries().some(e => e.listPriority === 7)) throw new Error('order ' + JSON.stringify(entries()))
    run('edit'); await until('edited', () => entries().some(e => (e.latency ?? e.ping) === 500))
    const removed = () => v('1.19.3') ? c.seen('player_remove').some(d => d.players.includes(LINE)) : c.seen(...LIST).some(d => (d.action === 4 || d.action === 'remove_player') ? d.data.some(e => (e.uuid ?? e.UUID) === LINE) : d.online === false && d.playerName === 'a line')
    c.got = c.got.filter(([n]) => n !== 'player_info' && n !== 'player_remove'); run('remove'); await until('removed', removed); await until('list told', () => /Renamed list \[(Line|a line)\][^]*Renamed list \[\]/.test(out))
    run('entry'); await until('entry again', () => entries().length)
    if (v('1.8')) { run('subtitle'); await until('subtitle', () => c.has('only this', ...TITLES)); run('hide'); await until('title hidden', () => v('1.17') ? c.seen('clear_titles').some(d => d.reset === false) : c.seen('title').some(d => d.action === (v('1.11') ? 4 : 3))) }
    // completion and the command tree
    if (!v('1.13')) {
      c.write('tab_complete', { text: 'na', assumeCommand: false, block: undefined, lookedAtBlock: undefined }); await until('asked', () => lobby.seen('tab_complete').length)
      lobby.last.write('tab_complete', { matches: ['name'] }); await until('suggestions', () => c.seen('tab_complete').some(d => d.matches.join() === 'name,for-na'))
    } else {
      const node = (name, children) => ({ flags: { unused: 0, has_custom_suggestions: 0, has_redirect_node: 0, has_command: name ? 1 : 0, command_node_type: name ? 1 : 0, allows_restricted: 0 }, children, extraNodeData: name ? { name } : undefined })
      lobby.last.write('declare_commands', { nodes: [node('', [1, 2]), node('secret', []), node('open', [])], rootIndex: 0 })
      await until('commands', () => c.seen('declare_commands').length); const tree = c.seen('declare_commands')[0]
      const top = tree.nodes[tree.rootIndex].children.map(i => tree.nodes[i].extraNodeData.name); if (top.includes('secret') || !top.includes('open') || !top.includes('do')) throw new Error('tree ' + top)
    }
    // cookies and packs of the server
    if (v('1.20.5')) {
      const put = (k, t) => lobby.last.write('store_cookie', { key: k, value: Buffer.from(t) })
      put('ext:private', 'x'); put('ext:first', 'x'); await until('cookie', () => c.seen('store_cookie').some(d => d.key === 'ext:first' && d.value.toString() === 'xCookieUse.Store')); if (c.has('ext:private', 'store_cookie')) throw new Error('private cookie')
      c.on('cookie_request', d => c.write('cookie_response', { key: d.cookie, value: Buffer.from(d.cookie) }))
      lobby.last.write('cookie_request', { cookie: 'ext:first' }); await until('cookie answer', () => lobby.seen('cookie_response').some(d => d.key === 'ext:first' && d.value.toString() === 'ext:otherCookieUse.Answer'))
    }
    if (v('1.20.3')) { lobby.last.write('remove_resource_pack', { uuid: undefined }); lobby.last.write('remove_resource_pack', { uuid: BAR }); await until('pack removed', () => c.seen('remove_resource_pack').length); if (c.seen('remove_resource_pack').length !== 1) throw new Error('all packs removed') }
    // servers that say no
    game.full = true; c.chat('/server game'); await until('sent back', () => c.has('back you go', ...CHAT) || c.has('already', ...CHAT))
    if (c.seen('login').length !== 1 && !v('1.20.2')) throw new Error('left the lobby')
    await sleep(200); game.full = false
    run('add'); await until('server added', () => out.includes('servers in: extra, out: '))
    // the other server
    const n = bars(); c.got = c.got.filter(([n]) => n !== 'player_info' && n !== 'player_remove'); const lost = removed
    const logins = c.seen('login').length; c.chat('/server game'); await until('game', () => c.seen('login').length > logins && game.last)
    if (v('1.20.2')) await until('bar again', () => bars() === n + ',0' || bars() === n + ',0,0'); else { await never('bar again', () => bars() !== n); if (!lost()) throw new Error('entry stayed') }
    if (game.hosts.at(-1) !== 'real.test+game') throw new Error('host ' + game.hosts.at(-1))
    if (v('1.19.3')) { c.got = c.got.filter(([n]) => n !== 'entity_sound_effect'); run('sound'); await until('sound of the other entity', () => c.seen('entity_sound_effect').some(d => d.entityId === 300)) }
    if (v('1.9')) { run('nobar'); await until('no bar', () => bars().endsWith(',1')) }
    if (c.over) throw new Error('ended ' + c.why)
    run('stop'); await until('last words', () => c.why.includes('sent before the stop')); await until('stopped', () => gone && out.includes('stopped'))
    console.log(`PASS ext ${version} (${log.length} steps)`); return true
  } catch (e) {
    console.log(`FAIL ext ${version}: ${e.stack.split('\n').slice(0, 2).join(' ')}\n   ${log.join(', ')}\n   ${out.trim().split('\n').slice(-4).join('\n   ')}`); return false
  } finally { proc.kill('SIGKILL'); clients.forEach(c => c.end()); servers.forEach(s => s.close()) }
}
(async () => {
  const r = await Promise.all(versions.map((v, i) => one(v, base + i * 5)))
  console.log(`${r.filter(Boolean).length} of ${r.length}`); process.exit(r.every(Boolean) ? 0 : 1)
})()
