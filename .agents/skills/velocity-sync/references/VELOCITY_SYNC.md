# Velocity sync record

Gate ports behavior from [PaperMC/Velocity](https://github.com/PaperMC/Velocity). This file is the
committed record of **which upstream commit we have positively verified as landed in Gate**, plus a
log of every upstream review since. It exists because that answer previously had to be reconstructed
by archaeology across branch names, commit contents and upstream dates.

If you sync from Velocity, or review an upstream range and decide nothing is portable, **append an
entry to the log below**. That is the whole maintenance burden.

## What this file claims — and what it does not

Read this before quoting the file anywhere.

**It claims:** upstream commit `a7581821` was ported into Gate as `48a7f91`, merged via PR #781 on
2026-06-16. That is a verified, evidenced fact — the Gate commit implements that upstream commit's
behavior (a shared per-proxy session ID, regenerated only once the proxy empties) and is pinned by
`pkg/edition/java/proxy/session_id_test.go`.

**It does not claim** that every upstream commit *before* `a7581821` was ported. Nothing in this
repository establishes that, and no record exists that could. The verification is per-commit, not
cumulative.

This is why the field below is called a **verified sync point as of** a commit — and never a claim of
general parity with upstream as of that commit. Those two sentences look alike and mean completely
different things. The second is the kind of claim that is true when written and quietly becomes a lie
nobody notices, so do not introduce it, or any paraphrase of it, anywhere in this file. Say what was
verified; say plainly what was not. The log is designed to grow forward from a point we can actually
stand behind, so coverage becomes provable going forward rather than asserted retroactively.

`upstream_sync_test.go` enforces this with an exact-match blocklist of phrasings. The banned phrasings
are deliberately spelled out in the test rather than here, so this file never contains the sentence it
forbids.

## Verified sync point as of

<!-- Machine-readable record. Parsed by TestVelocitySyncRecord* in upstream_sync_test.go.
     Keep this the first ```yaml block in the file. -->

```yaml
verified_sync_point:
  upstream_repo: PaperMC/Velocity
  upstream_branch: dev/3.0.0
  upstream_commit: a7581821fb72a3eb5011f725d8876c91aa7843e1
  upstream_subject: Use a shared per-proxy session ID for 26.2 login metrics
  upstream_date: 2026-06-16
  gate_commit: 48a7f910bdc2e7143294dedea326b445597226a9
  gate_merge_commit: 7496e3f0665c49f9d3f9045fe4d809ada7728893
  gate_pr: 781
  gate_date: 2026-06-16
  verified_on: 2026-07-28

log:
  - date: 2026-06-16
    kind: sync
    upstream_commit: a7581821fb72a3eb5011f725d8876c91aa7843e1
    gate_commit: 48a7f910bdc2e7143294dedea326b445597226a9
    gate_pr: 781
    summary: >-
      Ported upstream a7581821 (shared per-proxy session ID for 26.2 login metrics) along with
      Minecraft 26.2 protocol support. Landed on branch codex/sync-velocity-pr-14. This commit is
      also exactly the merge base of robinbraemer/Velocity@dev/3.0.0 with PaperMC/Velocity@dev/3.0.0.

  - date: 2026-07-28
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..PaperMC/Velocity@dev/3.0.0
    upstream_commit_count: 11
    ported: none
    summary: >-
      Reviewed all 11 upstream commits (8 files) individually; none carried behavior portable to Gate.
      Content was Gradle build/dependency churn, the Adventure 4->5 Java API migration
      (ConnectedPlayer/VelocityConsole sendMessage overloads, FacetPointers removal), a JLine console
      history variable and a Netty DNS resolver thread-pool fix — all constructs Gate has no
      counterpart for — plus release plumbing. The one apparent behavior change, removal of
      .downsampleColors() from PRE_1_16_SERIALIZER, was verified a no-op: Adventure 5 deleted that
      builder method, upstream already sets the same flag via JSONOptions.EMIT_RGB=FALSE, and Gate
      downsamples at the same <1.16 boundary via codec.JsonPre1_16 (NoDownsampleColor: false). No Gate
      change was made, so the verified sync point above is unchanged by this review.

  - date: 2026-09-19
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Rechecked official PaperMC/Velocity for Gate PR #1139 (Minecraft 26.3). Its dev/3.0.0 head
      resolves to 843a47e2; the compared range is the same 11 commits assessed on 2026-07-28,
      with no later commits or 26.3 protocol work in that branch. The prior review explains the
      per-commit decisions. PR #1139 obtained protocol 777 and packet mappings from Mojang's 26.3
      client artifact, so this check required no further port.

  - date: 2026-09-21
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for the Gate handshake-port fix (port decoded as signed int16, so a declared port
      >= 32768 reached routing as a negative port). dev/3.0.0 still resolves to 843a47e2 - the same
      head and the same 11 commits as the 2026-09-19 review - so there was no new upstream work to
      assess. The comparison for this change: upstream HandshakePacket.decode reads the field with
      buf.readUnsignedShort() and encode writes it with writeShort(), i.e. unsigned 16-bit semantics
      with Netty's silent truncation on an out-of-range write. Gate now reads/writes the field with
      util.ReadUint16/WriteUint16 (same wire bytes for 0-32767) and additionally rejects an
      out-of-range port in Encode rather than truncating it. Upstream cannot show the routing symptom
      because its virtual host is the cleaned host alone (cleanVhost(handshake.getServerAddress())),
      while Gate deliberately keeps the client-declared host:port in the virtual host, so Gate depends
      on the unsigned decode. No upstream behavior was ported, so the verified sync point is unchanged.

  - date: 2026-09-21
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for the Gate login RSA key size fix (auth.Options.PrivateKeyBits was inert and
      the login key size was not reachable from Gate's config; auth.privateKeyBits now sets it, and
      the login encryption packet bounds were raised so a bigger key can complete a login at all).
      dev/3.0.0 still resolves to 843a47e2 - the same head and the same 11 commits as the review entry
      above - so there was no new upstream work to assess. The comparison this change needed is the
      login encryption packet decoding: upstream EncryptionRequestPacket.decode reads the public key
      with readByteArray(buf, 256) and EncryptionResponsePacket.decode reads the shared secret with
      readByteArray(buf, 128) and the verify token with 128/256, i.e. exactly one 1024 bit RSA block.
      Upstream therefore cannot complete a login with a larger server key either - Gate inherited the
      same caps and has now lifted them to maxLoginEncryptionBytes (1024 bytes, one 8192 bit RSA
      ciphertext) so the configurable key size is usable. No upstream behavior was ported, so the
      verified sync point is unchanged.

  - date: 2026-09-21
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for the Gate netutil port-range fix (splitHostPort narrowed an unbounded
      strconv.Atoi result into a uint16, so "host:70000" wrapped to port 4464, "host:-1" to 65535
      and "host:99999999999999999999" to 65535). dev/3.0.0 still resolves to 843a47e2 - the same
      head and the same 11 commits as the two review entries above - so there was no new upstream
      work to assess. Gate's pkg/util/netutil accessors (HostStr/Port/PortStr/HostPort/Parse) have
      no upstream counterpart to diff against: Velocity keeps addresses as java.net.InetSocketAddress
      and com.velocitypowered.proxy.util.AddressUtil parses them from a java.net.URI into a Java int
      port, so no uint16 narrowing exists there. The comparison this change did need: upstream hands
      that int to new InetSocketAddress(address, port), which for 70000 and 65536 throws
      IllegalArgumentException("port out of range:70000"), i.e. upstream fails closed rather than
      reporting a different port (a literal "-1" is read by URI as "no port", so upstream falls back
      to 25565). Gate used to wrap the value and report a port that was never in the address; it now
      rejects an out-of-range port, matching upstream's fail-closed outcome. No upstream behavior was
      ported, so the verified sync point is unchanged.
  - date: 2026-09-27
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for Gate's stalled-backend diagnostics: a backend that accepts the TCP connection
      and never sends a packet, or stops sending for longer than readTimeout, is now reported with the
      backend name, its address and the stage the connection reached, instead of only ending in a
      generic disconnect. PaperMC/Velocity@dev/3.0.0 still resolves to 843a47e2 - the same head and
      the same 11 commits as the review entries above - so there is no new upstream work to assess.
      The comparison this change needed is upstream's own stalled-backend reporting:
      MinecraftConnection.exceptionCaught logs "{}: read timed out" at ERROR, but only for a
      connection that registered an association, and a backend connection's association renders as
      "[server connection] <player> -> <serverName>" (VelocityServerConnection.toString), while
      unassociated frontline connections stay quiet. Upstream therefore names the player and the
      backend server when the channel read timeout fires, but has no counterpart for the backend
      address or the connection stage, and no way to distinguish a backend that never sent a single
      byte (its stall just waits for the channel read timeout, which Gate's own connection layer does
      not enforce as documented either). Gate's log for this path was netmc's bare "read timeout";
      the new diagnostics add the backend name, address and stage plus the never-answered shape. No
      upstream behavior was ported, so the verified sync point is unchanged.
  - date: 2026-10-06
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for the Gate 26.3 command argument type fix (the brigadier registry resolved
      protocol 777 ids with the 1.21.6 table, so an operator's Commands packet carrying
      minecraft:dialog, now 58, or one of the five types 26.3 inserted failed to decode and the
      player was disconnected). PaperMC/Velocity@dev/3.0.0 still resolves to 843a47e2 - the same
      head and the same 11 commits as the review entries above. Velocity's default branch is now
      dev/4.0.0, where 26.3 support landed in dff94da2b3d79bff1874ecdf7320e178a8480625
      (PaperMC/Velocity#1867). Its ArgumentPropertyRegistry maps the same 26.3 ids as this change
      (context_float_provider 55, context_int_provider 56, slot_source 57, dialog 58, feature 59,
      swing_animation 60, uuid 61), and both agree with the vanilla 26.3 server data generator
      report (registries.json, minecraft:command_argument_type), which Gate's table was taken from.
      Only that commit was compared; the rest of dev/4.0.0 was not assessed here. No upstream code
      was ported, so the verified sync point is unchanged.
  - date: 2026-10-18
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for the Connect-edge duplicate-login fix (a player reconnecting after a kick,
      client timeout or half-open drop was refused with "You are already connected to this server!"
      because the previous registration was still in the map; on the edge this hit nine players on
      seven machines plus our own k8s join prober in six hours). PaperMC/Velocity@dev/3.0.0 still
      resolves to 843a47e2 - the same head and the same 11 commits as the review entries above - and
      dev/4.0.0 (5e641c6533db6b75a236b5ae79f76e27ad3169a8, 2026-10-07) carries the same registry code.
      Comparison: upstream unregisterConnection uses Map.remove(key, connection), i.e. value-scoped
      removal, and registerConnection uses putIfAbsent, so a connection that lost the registration
      race can never evict the winner; Gate had drifted to an unconditional delete(name)/delete(id),
      which let a refused duplicate's teardown remove the live player's registration (and mis-report
      its DisconnectEvent status). This change ports that value-scoping, and additionally supersedes -
      instead of refusing - a colliding registration whose connection is already closed or that never
      reached play, which upstream does not do: upstream has no abandoned-login case and would still
      refuse the reconnect. Nothing was taken from an upstream commit, so the verified sync point is
      unchanged.
  - date: 2026-10-20
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for the Gate config-state KnownPacks reply queue (the client's
      ServerboundKnownPacks reply is the packet that releases the backend's registry data; Gate dropped
      it when the backend config connection was not attached or not writable yet, which stalls the
      backend's CONFIGURATION stream silently and indefinitely - no error, no retry, no timeout).
      PaperMC/Velocity@dev/3.0.0 still resolves to 843a47e2 - the same head and the same 11 commits as
      the review entries above - so there was no new upstream work to assess. The comparison this
      change needed: upstream ClientConfigSessionHandler.handle(KnownPacksPacket) writes once through
      player.getConnectionInFlightOrConnectedServer().ensureConnected() and only when that connection
      is non-null, with no queue and no replay; it defers the write onto
      callConfigurationEvent().thenRun instead, so a reply arriving before the target server exists is
      lost inside the future as well - upstream narrows the window but has no durable path either.
      Gate's handler is invoked directly from the client config session handler, and this change keeps
      the reply and replays it in the same buffered flush that already carries queued config plugin
      messages (flushQueuedPluginMessagesTo) - a Gate-side addition, not a port. No upstream behavior
      was ported, so the verified sync point is unchanged.

  - date: 2026-11-07
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for the Gate AvailableCommands fail-open change (an undecodable backend command
      tree closed the backend connection, kicking a modded Forge 1.20.1 player ~1 s after placement on
      the Connect edge). PaperMC/Velocity@dev/3.0.0 still resolves to 843a47e2 - the same head and the
      same 11 commits as the review entries above - so there was no new upstream work to assess. The
      comparison this change needed: upstream AvailableCommandsPacket.decode builds the node list with
      ArgumentPropertyRegistry.readIdentifier, which throws IllegalArgumentException("Argument type
      identifier " + id + " unknown.") for any id outside its fixed vanilla table, and its node cycling
      failure throws IllegalStateException. Upstream is therefore fail-closed in exactly the same way
      and has no raw-frame fallback to port; Gate's change (AvailableCommands keeps the undecoded body
      in Raw, Encode writes it verbatim, and the play session handler forwards it untouched instead of
      closing) is a Gate-side addition for a topology upstream does not run: Gate is an extra proxy hop
      in front of a server it did not author, so a command tree it cannot parse must not be a
      session-fatal event. No upstream behavior was ported, so the verified sync point is unchanged.
  - date: 2026-11-22
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for the Gate duplicate-login change that supersedes a registration whose session
      the proxy is already kicking (a player kicked with "Internal server connection error" stayed
      refused with "You are already connected to this server!" for 21 hours on one Connect edge
      machine, because Gate's kick writes the farewell packet before closing and the close is what
      unregisters the player, and that write never returned). PaperMC/Velocity@dev/3.0.0 still
      resolves to 843a47e2 - the same head and the same 11 commits as the review entries above - so
      there was no new upstream work to assess. The comparison this change needed, read at 843a47e2:
      VelocityServer.registerConnection with onlineModeKickExistingPlayers=false uses putIfAbsent and
      refuses a colliding name or uuid with no notion of a session being disconnected, so upstream
      would refuse this reconnect too. Upstream is not immune to a kick whose write does not finish:
      MinecraftConnection.closeWith does writeAndFlush(msg).addListener(CLOSE), so the channel
      closes, and channelInactive unregisters the player, only after that write completes or
      something else closes the channel (not verified here which upstream timeout does that). What
      differs is that ConnectedPlayer.disconnect only schedules disconnect0 on the connection's event
      loop, so the caller, which in Gate is the new login's goroutine, is never blocked behind the
      write. With onlineModeKickExistingPlayers=true upstream calls
      existing.disconnect(duplicate_login) (also asynchronous) and then overwrites connectionsByName
      and connectionsByUuid without waiting for the old session to unregister; Gate's kick-existing
      branch now matches that outcome for a session that is already being kicked by releasing the
      slot instead of issuing a second synchronous Disconnect. The supersede rule itself is a
      Gate-side addition for Gate's synchronous CloseWith, not a port of an upstream commit, so the
      verified sync point is unchanged.
  - date: 2026-11-30
    kind: review
    upstream_range: 189dc72805e269f273874385225d86bdf06b0724..031ddf8ac5600b9dd4850d7fd6631571d4aef937
    upstream_commit_count: 24
    ported: >-
      Virtual-host query-property stripping (from 641892b279c97b6488dcba046655918ee2670d2d,
      HandshakeSessionHandler.cleanVhost); nothing else.
    summary: >-
      Minecraft 26.4 check. Mojang's latest release is still 26.3 (protocol 777, already in Gate
      since #1139); 26.4 is at 26.4-pre-2 (snapshot protocol 1073742174, the value BungeeCord ships
      for it). The range is upstream's open 26.4 PR #1913 (branch minecraft-26.4) on top of the
      dev/4.0.0 head; the PR assigns 778 in advance and is not merged. Its protocol changes (X25519
      plus HKDF-SHA256 login key exchange with a per-direction AES key and IV, encryption deferred
      behind ApplyOptions/OptionsApplied, compression switched on around LoginAcknowledged with a
      LoginSuccess options byte, renumbered play packets and command argument types, varint
      suggestion providers, JoinGame/Respawn field removals, Transfer properties, a 1024-character
      handshake host, client mod_list replay) are not ported: Gate's full proxy fails closed on an
      unknown protocol, and the release protocol number and layouts are not final before Mojang
      ships 26.4. Ported now is the one version-independent piece: a 26.4 client can append query
      properties to its handshake host ("host?_o=typed:port&_id=..."), for example after an SRV
      lookup, and Lite pipes 26.4 clients through, so lite.ClearVirtualHost now strips from the '?'
      on for routing, forced hosts and Bedrock virtual hosts, and modifyVirtualHost replaces only
      the host so the properties reach the backend as sent. Also found: dev/3.0.0, which every
      earlier entry compared, has been frozen at 843a47e2 since 2026-07-11; upstream development
      moved to the default branch dev/4.0.0. The 80 commits in
      843a47e2a38325309cd66133149fc9a984f76bb8..189dc72805e269f273874385225d86bdf06b0724 (dev/4.0.0
      after the dev/3.0.0 freeze) have NOT been reviewed, apart from a check that none changes
      cleanVhost or handshake host handling; they sit in this entry's history, so the next review must
      start from 843a47e2, not from 031ddf8a (tracked in gate#1400; full 26.4 port in gate#1401). No upstream commit landed in Gate, so the verified sync
      point is unchanged.

  - date: 2026-12-08
    kind: sync
    upstream_commit: b825fe6e304751fb03d8fd67a7f22370779cb2a1
    gate_commit: 9c0ba69572aa5afa9603809b345afe46767d7cd7
    gate_pr: 1408
    summary: >-
      Ported PaperMC/Velocity PR #1913 (Minecraft 26.4, protocol 778) from the resolved
      dev/4.0.0 head b825fe6e (merged 2026-12-07, 25 commits / 35 files). Wire-visible
      behavior ported into Gate: the X25519 + HKDF-SHA256 login key exchange with
      per-direction session keys and a base32hex hasJoined server id, encryption enabled
      only after hasJoined via ApplyOptions/OptionsApplied, threshold-only SetCompression
      with activation at LoginAcknowledged and the new LoginSuccess options byte (client and
      backend connections), JoinGame/Respawn dropping partialHashedSeed and isDebug, Transfer
      carrying Map<String,String> properties, the 1024-byte handshake host limit, the
      clientbound play renumbering from the inserted AddEntityMotion at 0x02, the renumbered
      brigadier argument-type registry (with the string split and minecraft:pattern), and the
      once-per-session minecraft:mod_list replay. Deliberately not ported: the Java
      SessionKeyExchange/KeyExchange class hierarchy (Gate implements the flow directly over
      Go crypto/ecdh and crypto/hkdf), Adventure API churn, and the JUnit fixture scaffolding
      (the same cases are covered as Go table tests). Two unregistered-passthrough decisions
      match upstream: clientbound play AddEntityMotion and configuration Commands are never
      decoded by Gate, so forwarding them as unknown packets is byte-exact. The verified sync
      point above is left unchanged: advancing it needs the merge commit, which did not exist
      when this entry was written.

  - date: 2026-12-27
    kind: review
    upstream_range: b825fe6e304751fb03d8fd67a7f22370779cb2a1..e91d99da3b8f62f3e668799ea81037338589d08a
    upstream_commit_count: 20
    ported: >-
      The Minecraft 26.4.1 protocol version entry (779, "26.4.1") from 97e42f5b; nothing else.
    summary: >-
      Minecraft 26.4.1 check against PaperMC/Velocity default branch dev/4.0.0, whose head
      resolves to e91d99da (2026-12-24). The range holds the #1913 merge commit (the 26.4 port
      reviewed on 2026-12-08) plus 19 later commits. Commit 5fd5a650 (#1935, 2026-12-13) first
      added "26.4.1" as an alias on protocol 778, and follow-up 97e42f5b (2026-12-15) split it
      out as MINECRAFT_26_4_1(779, "26.4.1") after 26.4.1-rc-3 bumped the protocol number, with
      no packet id or codec change. The 26.4.1 client jar registers the same protocol classes in
      the same order as 26.4 (no packet id moved), and Gate's protocol >= Minecraft_26_4
      branches already cover 779, so only the version table entry and the derived test
      expectations change. The remaining commits in the range (release plumbing, netty 4.2.22,
      the pearl and crumple dependency swaps, #1891 late client settings, #1926 locale matcher,
      #1942 kick reason, #1944 play flushes, #1941 native encryption, #1947 JLine and the
      AGENTS/CONTRIBUTING docs) are not ported here. The verified sync point is unchanged.
  - date: 2026-12-31
    kind: review
    upstream_range: e91d99da3b8f62f3e668799ea81037338589d08a..e1dd10a395fbdc6b5f0b9335472167bff90383ff
    upstream_commit_count: 3
    ported: none
    summary: >-
      Upstream check for the legacy resource pack handler deadlock fix (#1343), read at the
      dev/4.0.0 head e1dd10a3. LegacyResourcePackHandler keeps the previous response as a nullable
      Boolean, so no answer yet differs from a decline, and takes no lock. Gate's fix takes over the
      three states and fires events and writes packets outside its lock. Deliberate differences:
      an answer goes to the backend that asked, also after a switch and for an automatic decline
      (upstream writes to the connection in flight or forwards to the current server), and an
      answer without an open request is dropped instead of forwarded. The range holds a release,
      a snapshot bump and b50b9093 (packets during state transitions): Gate already acknowledges
      each StartUpdate once (pendingConfigurationSwitch), the encoder change is about netty
      reference counts, and dropping CustomClickAction for a backend outside CONFIG is not part of
      this change. The verified sync point is unchanged.

  - date: 2026-11-14
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for asynchronous Legacy Forge initial connection establishment. Official
      PaperMC/Velocity dev/3.0.0 still resolves to 843a47e2, the same head and 11 commits already
      reviewed on 2026-11-07, so there is no new upstream work to assess. At that head,
      AuthSessionHandler.connectToInitialServer returns a CompletableFuture and calls
      createConnectionRequest(...).fireAndForget() after the initial-server event; it does not
      block the client event loop waiting for backend JoinGame. Gate's synchronous request did
      block its client read loop, preventing FML|HS replies needed before JoinGame. Gate now
      starts that request in a goroutine for LegacyForge and unmarked Forge 1.7 (Undetermined17),
      after installing the initial PLAY handler and firing PostLoginEvent. This adapts Gate's
      Go connection lifecycle; no upstream commit was ported and the verified point is unchanged.

  - date: 2026-11-14
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Follow-up for early cancellation of asynchronous Legacy Forge connections. Upstream
      dev/3.0.0 remains at the same reviewed head and 11-commit range, with no new commits.
      VelocityServerConnection.connect schedules its backend connection on the player's Netty
      event loop; Gate instead coordinates the dial goroutine and teardown with s.mu.
      Gate now checks gracefulDisconnect under that mutex before publishing the backend socket,
      and closes a late socket outside the mutex to avoid synchronous Disconnected re-entry.
      A deterministic dial/teardown regression verifies EOF without a backend handshake,
      ErrClosedConn, no published connection, and released player registration. This is a
      Gate lifecycle correction, not an upstream commit port; the verified point is unchanged.
      Legacy Forge mod-list payload preservation: dev/3.0.0 still resolves to the last
      reviewed head and the same 11 previously reviewed commits; their prior decisions
      remain unchanged, with no new upstream commits. At this head,
      LegacyForgeUtil.readModList reads message.content().slice(), preserving the original
      packet reader position and payload. Gate's ReadMods instead replaced message.Data
      with the unread remainder, forwarding an empty FML|HS packet after a valid mod list.
      Removing that assignment restores the existing upstream behavior; no new commit was
      ported and the verified sync point is unchanged. Regression fixtures cover populated,
      empty, trailing-byte and malformed mod lists without mutating the forwarded payload.

  - date: 2026-11-14
    kind: review
    upstream_range: a7581821fb72a3eb5011f725d8876c91aa7843e1..843a47e2a38325309cd66133149fc9a984f76bb8
    upstream_commit_count: 11
    ported: none
    summary: >-
      Upstream check for the legacy announceForge status fix. PaperMC/Velocity dev/3.0.0 still
      resolves to 843a47e2, the same head and 11 commits reviewed on 2026-11-07, so there is no
      new upstream work to assess. At that head, api/util/ModInfo.DEFAULT is constructed with
      ImmutableList.of(), which serializes modList as [] rather than null. Gate's default
      nil Mods slice emitted null; Forge 1.7.10 and 1.12.x FMLClientHandler.bindServerListData
      require modList.getAsJsonArray() before displaying the modded-server status. Initializing
      Gate's default Mods as an empty slice restores that wire shape without inventing mods,
      changing the opt-in flag. The requested backend lookup was also compared with upstream
      connection/util/ServerListPingHandler: its separate MODS passthrough mode queries backends
      and copies the first available modinfo into the local ping before ProxyPingEvent. Gate
      adopts that metadata-only merge for announceForge, querying only Try (as requested, unlike
      upstream's forcedHosts-or-Try choice), using one ConnectionTimeout for sequential attempts
      and retaining its local MOTD/players/version/favicon. Gate additionally preserves raw
      forgeData/neoforgeData and falls back to the empty list on query failure. The existing
      Lite resolver is unchanged. No new upstream commit was ported; the verified point is unchanged.

  - date: 2026-12-31
    kind: review
    upstream_range: e91d99da3b8f62f3e668799ea81037338589d08a..e1dd10a395fbdc6b5f0b9335472167bff90383ff
    upstream_commit_count: 3
    ported: none
    summary: >-
      Follow-up to the announceForge backend lookup of the 2026-11-14 entry. The dev/4.0.0 head is
      still e1dd10a3, so there are no new commits to assess. Gate now takes the servers from the
      forced hosts of the ping's host and falls back to Try, as upstream does. Deliberate
      differences: each server gets one second instead of a share of ConnectionTimeout, and pings
      share one lookup per server, forced host and protocol version whose result is kept for ten
      seconds, so pings cannot be turned into backend connections. The verified sync point is
      unchanged.
  - date: 2026-12-31
    kind: review
    upstream_range: e91d99da3b8f62f3e668799ea81037338589d08a..e1dd10a395fbdc6b5f0b9335472167bff90383ff
    upstream_commit_count: 3
    ported: none
    summary: >-
      Comparison for offlineModeUsernameBlacklistOnlinePlayers, which adds a check to
      registerConnection. The dev/4.0.0 head is still e1dd10a3, so there are no new commits to
      assess. Upstream has no such option. The check is Gate-specific, off by default, and leaves
      the duplicate login rules unchanged while it is off. The verified sync point is unchanged.

  - date: 2026-12-31
    kind: review
    upstream_range: e91d99da3b8f62f3e668799ea81037338589d08a..e1dd10a395fbdc6b5f0b9335472167bff90383ff
    upstream_commit_count: 3
    ported: none
    summary: >-
      Upstream check for three fixes, read at the dev/4.0.0 head e1dd10a3, which is still the one of
      the review of #1343. ComponentHolder turns a tag into JSON without a stringified form in between
      and renames an empty key to text; BinaryTagToJSON now reads the tag directly too, but unwraps
      {"": element} in lists as Java does, which also fits elements that are no text. The packet
      limiter counts the length of the frame, and separately the decompressed bytes; Gate's counter
      is now the frame also with compression, and the second limit stays out. connection-timeout is
      only the TCP connect timeout there, so no question to the player runs into it. Gate keeps its
      wider join budget, which frees registrations of stuck joins, but stops it while the player
      answers a resource pack request or a code of conduct. The verified sync point is unchanged.
```

## The log

The `log` list answers the question a single SHA cannot: **"was upstream commit X ever considered?"**
A `sync` entry records upstream work that was ported. A `review` entry records an upstream range that
was examined and deliberately not ported, with the reason — a reviewed-and-rejected commit is a
different state from an unseen one, and only the log distinguishes them.

### Appending an entry

Add a new item to the end of `log`, newest last. Fields:

| Field | Applies to | Meaning |
|---|---|---|
| `date` | both | ISO `YYYY-MM-DD` of the sync or review |
| `kind` | both | `sync` or `review` |
| `summary` | both | What was ported, or what was reviewed and why it was not ported |
| `upstream_commit` | `sync` | Full 40-hex upstream SHA that was ported |
| `gate_commit` | `sync` | Full 40-hex Gate SHA that landed it |
| `gate_pr` | `sync` | Gate PR number |
| `upstream_range` | `review` | The upstream range examined |
| `upstream_commit_count` | `review` | How many commits the range held |
| `ported` | `review` | `none`, or what was taken from the range |

When an entry is a `sync` that advances the verified point, **also update `verified_sync_point`** to
that commit pair and set `verified_on` to the date you confirmed it. Verify before you write it: the
Gate commit should demonstrably implement the upstream commit's behavior, ideally with a test.

### Reviewing an upstream range

PaperMC/Velocity's default branch is the upstream reference: `dev/4.0.0` since July 2026. `dev/3.0.0`
is frozen at 843a47e2, so the log entries that compare against it saw no upstream work after that
commit. Compare the default branch's resolved head with the last reviewed head in the log to identify
new work.

For new Minecraft Java versions and Velocity-derived Gate changes, follow
`.agents/skills/velocity-sync/SKILL.md` and record the resolved comparison head, not only a moving
branch name.

One filter is worth knowing up front: Gate does not track Adventure's **Java API**. It uses its own Go
stack (`go.minekube.com/common/minecraft/component`), kept aligned with Adventure by hand at the
**wire format** level only — see the codec presets and their "Equivalent to ..." comments in
`pkg/edition/java/proto/util/chat.go`. Adventure builder/overload/type churn is therefore permanently
non-portable and can be filtered out on sight; only wire-format and protocol changes matter.

## Related

- `AGENTS.md` — Gate's project agent memory, which points here.
- `upstream_sync_test.go` at the repo root — the guard over this file. It checks shape, not truth; read its header
  comment for exactly what it does and does not prove.
