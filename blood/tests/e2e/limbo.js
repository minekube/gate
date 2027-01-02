// node limbo.js LIMBO_BINARY PORT : apps/limbo, with a scripted client, with clients that misbehave, and with many
const mc = require('minecraft-protocol'); const { spawn, execFileSync } = require('child_process'); const net = require('net')
const [bin, port] = [process.argv[2], +process.argv[3]]
const version = '1.21.11', SECRET = 'hush', log = []
const sleep = ms => new Promise(r => setTimeout(r, ms))
const until = async (what, f, ms = 10000) => { const t = Date.now(); while (!await f()) { if (Date.now() - t > ms) throw new Error('timeout: ' + what); await sleep(20) } log.push(what) }
const forwarded = (secret, ...more) => ['limbo.test', '192.0.2.7', '0'.repeat(29) + 'abc', JSON.stringify([...more, { name: 'bungeeguard-token', value: secret }])].join('\0')
const varint = n => { const b = []; while (n > 127) { b.push((n & 127) | 128); n >>>= 7 } b.push(n); return Buffer.from(b) }
const str = s => Buffer.concat([varint(Buffer.byteLength(s)), Buffer.from(s)])
const frame = (...parts) => { const b = Buffer.concat(parts); return Buffer.concat([varint(b.length), b]) }
// What a client sends until it is in the limbo.
const JOIN = [frame(varint(0), varint(774), str(forwarded(SECRET)), Buffer.from([1, 1]), varint(2)), frame(varint(0), str('Raw'), Buffer.alloc(16)), frame(varint(3)), frame(varint(7), varint(0)), frame(varint(3))]

async function main () {
  let out = '', code = null
  const proc = spawn(bin, [String(port), SECRET]); proc.stderr.on('data', d => { out += d }); proc.on('exit', (c, s) => { code = c ?? s })
  process.on('exit', () => proc.kill('SIGKILL'))
  const join = (username, host = forwarded(SECRET, { name: 'textures', value: 'face' })) => {
    const c = mc.createClient({ host: '127.0.0.1', port, version, username, auth: 'offline', fakeHost: host })
    c.got = []; c.why = ''; c.over = false
    c.on('packet', (d, m) => { c.got.push([m.name, d]); if (/disconnect/.test(m.name)) c.why += JSON.stringify(d); if (m.name === 'position') c.write('teleport_confirm', { teleportId: d.teleportId }) })
    c.on('error', e => { c.why += e.message }); c.on('end', () => { c.over = true })
    c.seen = name => c.got.filter(([n]) => n === name).map(([, d]) => d)
    c.has = (name, text) => c.seen(name).some(d => JSON.stringify(d).includes(text))
    return c
  }
  const raw = () => { const s = net.connect(port, '127.0.0.1'); s.over = false; s.on('error', () => {}); s.on('close', () => { s.over = true }); return s }
  const into = () => { const s = raw(); for (const p of JOIN) s.write(p); return s }
  const use = frame(varint(64), varint(0), varint(1), Buffer.alloc(8))
  let deaf
  // All but the deaf one.
  const online = async () => (await mc.ping({ host: '127.0.0.1', port, version })).players.online - (deaf.over ? 0 : 1)
  const click = (c, slot) => c.write('window_click', { windowId: 1, stateId: 1, slot, mouseButton: 0, mode: 0, changedSlots: [], cursorItem: undefined })
  try {
    await until('listens', () => out.includes('listens'))
    const a = join('Alex')
    // Two that never read: one uses its item all the time, one asks for the status. They only notice their end because they write.
    const since = Date.now(); let lasted = 0
    const pester = (s, packet) => { s.pause(); const busy = setInterval(() => s.write(Buffer.concat(Array(5).fill(packet))), 20); s.on('close', () => clearInterval(busy)); return s }
    deaf = pester(into(), use); deaf.on('close', () => { lasted = Date.now() - since })
    const asking = raw(); asking.write(frame(varint(0), varint(774), str('x'), Buffer.from([1, 1]), varint(1))); pester(asking, frame(varint(0)))
    await until('stands on the floor', () => a.seen('map_chunk').length === 9)
    await until('has a skin', () => a.has('player_info', 'face'))
    await until('is greeted', () => a.has('system_chat', 'Welcome, Alex'))
    await until('has the item', () => a.has('window_items', 'Menu'))
    a.write('use_item', { hand: 0, sequence: 1, rotation: { x: 0, y: 0 } })
    await until('opens the menu', () => a.seen('open_window').length === 1 && a.has('window_items', 'How long?'))
    click(a, 0)
    await until('clicks', () => a.has('system_chat', 'Still waiting') && a.seen('sound_effect').length === 1)
    click(a, 1)
    await until('sees other items', () => a.has('window_items', 'Empty'))
    a.write('chat_command', { command: 'close' })
    await until('closes the menu', () => a.seen('close_window').length === 1)
    // The last slots of every window are the hotbar, which a client empties if they are.
    await until('keeps the item', () => a.seen('window_items').length > 2 && a.seen('window_items').every(d => JSON.stringify(d.items.at(d.windowId === 0 ? 36 : -9)).includes('Menu')))

    // A client that shows forms, as Geyser does for one of the Bedrock edition.
    const bed = join('Bed'); await until('joins from Bedrock', () => bed.has('window_items', 'Menu'))
    const channel = (name, data) => bed.write('custom_payload', { channel: name, data })
    channel('minecraft:register', Buffer.from('floodgate:skin\0floodgate:form'))
    bed.write('use_item', { hand: 0, sequence: 1, rotation: { x: 0, y: 0 } })
    const forms = () => bed.seen('custom_payload').filter(d => d.channel === 'floodgate:form').map(d => d.data)
    await until('gets a form', () => forms().length === 1 && forms()[0][0] === 0 && JSON.parse(forms()[0].subarray(3)).buttons[0].text === 'How long?')
    channel('floodgate:form', Buffer.concat([forms()[0].subarray(1, 3), Buffer.from('0\n')]))
    await until('chooses in it', () => bed.has('system_chat', 'Still waiting'))
    if (bed.seen('open_window').length) throw new Error('a window next to the form')
    bed.end(); await until('leaves', async () => await online() === 1)

    a.write('position', { x: 90, y: 200, z: 5, flags: { onGround: true, hasHorizontalCollision: false } })
    await until('comes back from far away', () => a.seen('position').length === 2)
    if (await online() !== 1) throw new Error('the status does not count the player')

    const b = join('Bob', forwarded('hus'))
    await until('refuses those without the secret', () => b.over && b.why.includes('through the proxy'))

    // Misbehaving clients, who must not disturb Alex.
    const noise = []
    for (let i = 0; i < 100; i++) { const s = raw(); s.resume(); noise.push(s); s.write(Buffer.from(Array.from({ length: 1 + i * 7 }, (_, j) => (j * 31 + i * 17) & 255))); if (i % 2) s.end() }
    for (let id = 0; id < 70; id++) { const s = into(); s.resume(); noise.push(s); s.write(frame(varint(id), Buffer.from([255, 255, 255, 255, 255]))); s.write(frame(varint(id))) }
    const large = into(); large.resume(); large.write(Buffer.concat([varint(2097151), Buffer.alloc(200000)]))
    const flood = into(); flood.resume(); for (let i = 0; i < 20; i++) flood.write(Buffer.concat(Array(200).fill(frame(varint(27), Buffer.alloc(8)))))
    await until('ends oversized frames and floods', () => large.over && flood.over)
    noise.forEach(s => s.destroy())
    await until('forgets them', async () => await online() === 1)
    if (a.over) throw new Error('Alex is gone: ' + a.why)

    // Players who open windows all the time get a few of them, and nobody else notices.
    const rss = () => +execFileSync('ps', ['-o', 'rss=', '-p', String(proc.pid)]).toString()
    const greedy = Array.from({ length: 50 }, () => { const s = into(); s.got = 0; s.on('data', d => { s.got += d.length }); return s })
    await until('has guests with many wishes', async () => await online() === 51 && greedy.every(s => s.got > 50000))
    const calm = rss(), had = greedy.map(s => s.got)
    for (let i = 0; i < 180; i++) { greedy.forEach(s => s.write(Buffer.concat(Array(8).fill(use)))); await sleep(15) }
    const grown = rss() - calm, most = Math.max(...greedy.map((s, i) => s.got - had[i]))
    if (greedy.some(s => s.over) || most > 40000 || grown > 15000) throw new Error(`a flood of wishes: ${most} bytes for one, ${grown} KB more memory`)
    log.push('has enough of wishes')
    a.write('use_item', { hand: 0, sequence: 2, rotation: { x: 0, y: 0 } })
    await until('still listens to Alex', () => a.seen('open_window').length === 2)
    greedy.forEach(s => s.destroy())

    const crowd = async n => { const all = Array.from({ length: n }, () => { const s = into(); s.resume(); return s }); await until(`${n} at once`, async () => await online() === n + 1); all.forEach(s => s.destroy()); await until('all gone', async () => await online() === 1) }
    await crowd(300); const before = rss()
    for (let i = 0; i < 5; i++) await crowd(300)
    const after = rss(); log.push(`${before} -> ${after} KB`)
    if (after > before * 1.5) throw new Error(`memory grew from ${before} to ${after} KB`)

    // How much the system keeps for it differs, so only the missing answer tells. Alex, who answers, stays.
    await until('ends those who do not read', () => deaf.over && asking.over, 45000)
    if (lasted < 25000) throw new Error(`ended one after ${lasted} ms, before it had time to answer`)
    if (a.over) throw new Error('Alex is gone: ' + a.why)

    a.write('chat_command', { command: 'leave' })
    await until('is kicked', () => a.over && a.why.includes('Bye'))
    const c = join('Cleo'); await until('joins again', () => c.seen('map_chunk').length === 9)
    proc.kill('SIGTERM')
    await until('says goodbye and ends', () => c.over && c.why.includes('restarting') && code === 0)
    console.log('ok ' + log.join(', ')); process.exit(0)
  } catch (e) { console.log(`FAIL ${e.message}\nafter ${log.join(', ')}\n${code === null ? '' : 'ended with ' + code}\n${out.slice(-1500)}`); process.exit(1) }
}
main()
