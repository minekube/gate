# Changelog

## [0.91.0](https://github.com/minekube/gate/compare/v0.90.1...v0.91.0) (2027-01-02)


### Features

* **connect:** tell the tunnel service the newest version that Gate accepts ([#1518](https://github.com/minekube/gate/issues/1518)) ([33695c1](https://github.com/minekube/gate/commit/33695c120c1c4121d019eac67373c52a1dd9627f))

## [0.90.1](https://github.com/minekube/gate/compare/v0.90.0...v0.90.1) (2027-01-02)


### Bug Fixes

* **deps:** Update geyserlite to v0.7.16 ([#1516](https://github.com/minekube/gate/issues/1516)) ([26ad20e](https://github.com/minekube/gate/commit/26ad20e069335db38ae99a47415c32c6033b96d0))

## [0.90.0](https://github.com/minekube/gate/compare/v0.89.0...v0.90.0) (2027-01-02)


### Features

* **blood:** ship the licenses of what is linked into the programs ([15b252a](https://github.com/minekube/gate/commit/15b252a19e7a3f46e872ec361f66536387047395))
* **blood:** Vivianite translates between Minecraft versions ([94ef359](https://github.com/minekube/gate/commit/94ef359201c851a5048ea19ece5935b9a5e3865e))
* every release also has Gate in Blood, as a beta ([abc64ac](https://github.com/minekube/gate/commit/abc64acc78a567d2397d41c2d3be85f462cb2377))
* Gate in Blood, released next to the Go Gate ([9d63003](https://github.com/minekube/gate/commit/9d6300331771be83744ece82e9486ff6883ead84))


### Bug Fixes

* **blood:** update Blood to 0.0.30 ([890d482](https://github.com/minekube/gate/commit/890d482e665118e0ca1a240859af12bfea2d062b))
* **blood:** what the review of Vivianite and the releases found ([df4000f](https://github.com/minekube/gate/commit/df4000fa03a39820a1494aff8905246f90602b3c))

## [0.89.0](https://github.com/minekube/gate/compare/v0.88.5...v0.89.0) (2027-01-01)


### Features

* **via:** Vivianite translates between Minecraft versions ([#1513](https://github.com/minekube/gate/issues/1513)) ([3b3a601](https://github.com/minekube/gate/commit/3b3a601912d02149ab1433b3eb02f630d27dfa7d))

## [0.88.5](https://github.com/minekube/gate/compare/v0.88.4...v0.88.5) (2026-12-31)


### Bug Fixes

* **java:** count a code of conduct answer for the backend that asked ([cc143da](https://github.com/minekube/gate/commit/cc143dae94f2d0c2e008a9f637ddbd18b901b2ba))
* **java:** count the whole frame of a compressed packet ([167fad5](https://github.com/minekube/gate/commit/167fad5cdc76ffce18512581bbc5027c7d1c696f))
* **java:** give each player of a send command their own join budget ([c0d4ad8](https://github.com/minekube/gate/commit/c0d4ad8c090d27933fae3e3ab62cbfdf127ba655))
* **java:** keep every part of a text component read from NBT ([c3a4484](https://github.com/minekube/gate/commit/c3a44848368419a0db1971873a6e4ff7803cdd85))
* **java:** keep fractions, longs and nested lists when writing NBT ([e9ffb11](https://github.com/minekube/gate/commit/e9ffb11bd15ad87a26d7f9d6f5c08f264aff907f))
* **java:** keep large whole numbers and read number suffixes of SNBT ([16ab9d8](https://github.com/minekube/gate/commit/16ab9d8d7f141be27de868e15582a39dcabef418))
* **java:** pause the join budget only for questions of its own backend ([d332399](https://github.com/minekube/gate/commit/d33239923b5399a9b11a8824211ac271f453726a))
* **java:** pause the join budget while the player answers the backend ([63ede11](https://github.com/minekube/gate/commit/63ede11cb466a655f69ebe98f83cf5ee0fe6760d))
* **java:** read integer suffixes of SNBT only on integers ([bafb96d](https://github.com/minekube/gate/commit/bafb96dfa47ce57e352398b34eaf841da5d532bb))
* **java:** unwrap mixed lists of a tag as Java does ([689a704](https://github.com/minekube/gate/commit/689a70479811e96756a1e5198fa9e18f49ed9349))
* **java:** write lists of mixed types back to NBT ([7a39e97](https://github.com/minekube/gate/commit/7a39e97576dfa1a2dd86328fcf178f2f79b836cc))

## [0.88.4](https://github.com/minekube/gate/compare/v0.88.3...v0.88.4) (2026-12-31)


### Performance Improvements

* **codec:** forward unchanged compressed packets without compressing again ([#1504](https://github.com/minekube/gate/issues/1504)) ([fc023b7](https://github.com/minekube/gate/commit/fc023b70461e5a580f84eb237d8f28a860756622))

## [0.88.3](https://github.com/minekube/gate/compare/v0.88.2...v0.88.3) (2026-12-31)


### Performance Improvements

* **netmc:** set timeouts less often and flush without copying ([#1505](https://github.com/minekube/gate/issues/1505)) ([6f44926](https://github.com/minekube/gate/commit/6f44926a59dc0df189ab6654fc0257468c0739ed))

## [0.88.2](https://github.com/minekube/gate/compare/v0.88.1...v0.88.2) (2026-12-31)


### Bug Fixes

* **events:** allow waiting for handlers while first events start ([#1499](https://github.com/minekube/gate/issues/1499)) ([96b02cd](https://github.com/minekube/gate/commit/96b02cd6547944303ea6aff69c150992de8a0531))

## [0.88.1](https://github.com/minekube/gate/compare/v0.88.0...v0.88.1) (2026-12-31)


### Bug Fixes

* check the reserved name when the player registers ([6017430](https://github.com/minekube/gate/commit/60174305ec497fde0b9c0ec973490048279e0045))
* reserve connected authenticated player names from offline logins ([0245970](https://github.com/minekube/gate/commit/0245970bf5b63204525dbab5a530a2e3f1f9a745))

## [0.88.0](https://github.com/minekube/gate/compare/v0.87.7...v0.88.0) (2026-12-31)


### Features

* **lite:** add configurable disconnect messages ([33ff771](https://github.com/minekube/gate/commit/33ff771a8dfee5712851330648a1231fdee912ca))
* **lite:** apply the disconnect messages without a restart ([7596a35](https://github.com/minekube/gate/commit/7596a354eeaaae8b58731f9ab1b2f230188741d4))


### Bug Fixes

* **lite:** keep the connection close silent unless a message is set ([0852b13](https://github.com/minekube/gate/commit/0852b1378464f50d55bba3f15fa634671d5e83ec))
* **lite:** read the login packet before sending the disconnect message ([4f1c7cf](https://github.com/minekube/gate/commit/4f1c7cf942381a2de6c5619fba039246c62ae922))
* send named colors in the login disconnect to clients before 1.16 ([7b828e3](https://github.com/minekube/gate/commit/7b828e32bf8f5b1ff8476a9c7181510e511ac9ca))

## [0.87.7](https://github.com/minekube/gate/compare/v0.87.6...v0.87.7) (2026-12-31)


### Bug Fixes

* advertise backend Forge mod lists ([20eee62](https://github.com/minekube/gate/commit/20eee62fbf0c49e1d3b1aecf2bac6c6a32afb1a3))
* **ping:** bound and share backend lookups for announceForge ([1f48755](https://github.com/minekube/gate/commit/1f48755590ebee930a8a3297f48711481a9a515b))
* **ping:** use forced hosts for the announceForge mod list ([928df13](https://github.com/minekube/gate/commit/928df13fc0c62a6d65103644a4e1435f7c3430fe))

## [0.87.6](https://github.com/minekube/gate/compare/v0.87.5...v0.87.6) (2026-12-31)


### Bug Fixes

* **config:** keep default timeouts at seconds instead of days ([#1492](https://github.com/minekube/gate/issues/1492)) ([3732c2c](https://github.com/minekube/gate/commit/3732c2c9285debaa2dc3c78a1cecdbd07d25a006))

## [0.87.5](https://github.com/minekube/gate/compare/v0.87.4...v0.87.5) (2026-12-31)


### Bug Fixes

* close late backend connections after player teardown ([ad9e619](https://github.com/minekube/gate/commit/ad9e61956ac2caf533faf588dc19f5b776777c6e))
* ignore Forge handshake messages before a backend is connected ([c646586](https://github.com/minekube/gate/commit/c646586953e5526597909d69c2aa08fc97527fc2))
* preserve legacy Forge mod-list payload when forwarding ([a113d19](https://github.com/minekube/gate/commit/a113d1917ad460d362f24a9f60f48548a18c2cd5))
* unblock Legacy Forge handshake during initial connection ([76747f2](https://github.com/minekube/gate/commit/76747f24b8df080a67edbd983f3fda7d5c6910c5))
* write 1.7 byte array lengths as a short ([de96867](https://github.com/minekube/gate/commit/de968679342a47ade7d5f022f9c1c12f958d45f5))

## [0.87.4](https://github.com/minekube/gate/compare/v0.87.3...v0.87.4) (2026-12-31)


### Bug Fixes

* **resourcepack:** fix deadlock in legacy resource pack handler ([7e64c92](https://github.com/minekube/gate/commit/7e64c921d77ea10b42060bb27d348a4f16a87f1f))

## [0.87.3](https://github.com/minekube/gate/compare/v0.87.2...v0.87.3) (2026-12-30)


### Bug Fixes

* **bedrock:** keep any backend Floodgate from kicking Bedrock players for their skin ([#1485](https://github.com/minekube/gate/issues/1485)) ([f478976](https://github.com/minekube/gate/commit/f478976040c72537ee7230665f43c92590c44287))

## [0.87.2](https://github.com/minekube/gate/compare/v0.87.1...v0.87.2) (2026-12-30)


### Bug Fixes

* **java:** keep a server switch intact when the last server is not done ([#1480](https://github.com/minekube/gate/issues/1480)) ([9c03079](https://github.com/minekube/gate/commit/9c030796a5014675cd8b66eb099b029674fcc547))

## [0.87.1](https://github.com/minekube/gate/compare/v0.87.0...v0.87.1) (2026-12-30)


### Bug Fixes

* **java:** end the configuration of every server only after the client finished ([#1473](https://github.com/minekube/gate/issues/1473)) ([bc97f51](https://github.com/minekube/gate/commit/bc97f517e22bf56def5508a78dd519dc1966224a))

## [0.87.0](https://github.com/minekube/gate/compare/v0.86.1...v0.87.0) (2026-12-29)


### Features

* **bedrock:** choose the engine automatically, Geyserite unless GeyserLite is ahead ([#1471](https://github.com/minekube/gate/issues/1471)) ([c3ab78f](https://github.com/minekube/gate/commit/c3ab78f296b85f9c177f1d6f1b6dcc355cb20a51))

## [0.86.1](https://github.com/minekube/gate/compare/v0.86.0...v0.86.1) (2026-12-29)


### Bug Fixes

* **java:** be ready for the JoinGame before the server is asked for it ([#1469](https://github.com/minekube/gate/issues/1469)) ([28b3da6](https://github.com/minekube/gate/commit/28b3da6b89e05c13e121d5ba8e689aef4fcc0f3e))

## [0.86.0](https://github.com/minekube/gate/compare/v0.85.2...v0.86.0) (2026-12-29)


### Features

* **bedrock:** run Geyserite as a managed engine ([c216836](https://github.com/minekube/gate/commit/c2168367e57fe773b84f2906b2e7e0010d25429f))


### Bug Fixes

* **bedrock:** let players read why they leave when Gate stops ([be77fcb](https://github.com/minekube/gate/commit/be77fcbf9bf040c4e958dc77cace68503cbf04c3))
* **bedrock:** make the stop of the Bedrock support safe ([997bccd](https://github.com/minekube/gate/commit/997bccd9ff02b16f31461a64549b87b662be2f71))
* **java:** forward the answer to a backend's resource pack only once ([1878832](https://github.com/minekube/gate/commit/1878832add9252d6ab32fd8ad078c3d70308933b))
* **java:** tell players why a switch of servers failed ([7d77187](https://github.com/minekube/gate/commit/7d77187066815858c7bcc281dc33dd2ab3081f87))

## [0.85.2](https://github.com/minekube/gate/compare/v0.85.1...v0.85.2) (2026-12-29)


### Bug Fixes

* **java:** keep the client's reconfiguration answer from the next server ([#1466](https://github.com/minekube/gate/issues/1466)) ([b47927b](https://github.com/minekube/gate/commit/b47927b5d1a4778d481b067b84e321163a10d705))

## [0.85.1](https://github.com/minekube/gate/compare/v0.85.0...v0.85.1) (2026-12-29)


### Bug Fixes

* **java/proxy:** forward the client's reconfiguration ack to the in-flight redirect target ([#1463](https://github.com/minekube/gate/issues/1463)) ([81350c2](https://github.com/minekube/gate/commit/81350c2eaf2f01a9964a2946b8cba7c9f7e29efe))

## [0.85.0](https://github.com/minekube/gate/compare/v0.84.18...v0.85.0) (2026-12-27)


### Features

* **java:** support Minecraft 26.4.1 (protocol 779) ([#1459](https://github.com/minekube/gate/issues/1459)) ([fb15342](https://github.com/minekube/gate/commit/fb153421bbd0a93a429aa725fde699210728a843))

### Contributors

* Thanks to [@fabirednik](https://github.com/fabirednik), who diagnosed the 26.4.1 protocol bump and opened the first fix PR ([#1455](https://github.com/minekube/gate/pull/1455)).

## [0.84.18](https://github.com/minekube/gate/compare/v0.84.17...v0.84.18) (2026-12-27)


### Bug Fixes

* **install:** probe gate --version in the Linux install script ([#1457](https://github.com/minekube/gate/issues/1457)) ([771cc3b](https://github.com/minekube/gate/commit/771cc3bf5f146f837c5db91e0087af50ecb0cbc9))

## [0.84.17](https://github.com/minekube/gate/compare/v0.84.16...v0.84.17) (2026-12-20)


### Bug Fixes

* bound dynamic ViaLite translation runtimes (maxDynamicBackends + dynamicBackendMemoryMB) ([#1449](https://github.com/minekube/gate/issues/1449)) ([48e26f8](https://github.com/minekube/gate/commit/48e26f8ff64d0bb2d1498c2db335299c5155c711))

## [0.84.16](https://github.com/minekube/gate/compare/v0.84.15...v0.84.16) (2026-12-20)


### Bug Fixes

* **netmc:** bound the staged write buffer for a stalled peer ([#1447](https://github.com/minekube/gate/issues/1447)) ([907ccbd](https://github.com/minekube/gate/commit/907ccbd9c67177f6a5b1fb57a20acdab407a916b))

## [0.84.15](https://github.com/minekube/gate/compare/v0.84.14...v0.84.15) (2026-12-18)


### Bug Fixes

* **proxy:** forward a proxy-style switch JoinGame on a reused backend connection ([#1445](https://github.com/minekube/gate/issues/1445)) ([7f31dd9](https://github.com/minekube/gate/commit/7f31dd91d1b23dedb476c52326231638b800925c))
* reset finishedUpdate in backendConfigSessionHandler.Activated; arm a one-shot switchJoinPending on the serverConnection when a proxy-style reconfiguration cycle for the already-connected server completes, and let exactly that next backend JoinGame through (consumed on use, cleared when a new StartUpdate cycle begins). True duplicates are still dropped. ([7f31dd9](https://github.com/minekube/gate/commit/7f31dd91d1b23dedb476c52326231638b800925c))

## [0.84.14](https://github.com/minekube/gate/compare/v0.84.13...v0.84.14) (2026-12-15)


### Bug Fixes

* **proxy:** enforce backend switch ownership and idempotent handoff ([#1442](https://github.com/minekube/gate/issues/1442)) ([516b3b4](https://github.com/minekube/gate/commit/516b3b46f4356b1720660ba10b4e69ea109577f7))

## [0.84.13](https://github.com/minekube/gate/compare/v0.84.12...v0.84.13) (2026-12-15)


### Bug Fixes

* **netmc:** prevent close re-entrancy deadlock and writes holding codec lock ([#1438](https://github.com/minekube/gate/issues/1438)) ([04edfd9](https://github.com/minekube/gate/commit/04edfd9f7037baf3c409db61e31eb90c56fcf4de))

## [0.84.12](https://github.com/minekube/gate/compare/v0.84.11...v0.84.12) (2026-12-15)


### Bug Fixes

* **netmc:** close remaining codec boundary and teardown findings ([#1436](https://github.com/minekube/gate/issues/1436)) ([de941a4](https://github.com/minekube/gate/commit/de941a4907e961de1d1ae9a386c09cc5e9c00509))

## [0.84.11](https://github.com/minekube/gate/compare/v0.84.10...v0.84.11) (2026-12-15)


### Bug Fixes

* **netmc:** order compression and encryption toggles against traffic ([#1434](https://github.com/minekube/gate/issues/1434)) ([3e8ff65](https://github.com/minekube/gate/commit/3e8ff65151ecb06abee9bd415ea21b365302b7d6))

## [0.84.10](https://github.com/minekube/gate/compare/v0.84.9...v0.84.10) (2026-12-14)


### Bug Fixes

* **netmc:** resolve protocol, play queue and session handler races ([#1432](https://github.com/minekube/gate/issues/1432)) ([20c7ec2](https://github.com/minekube/gate/commit/20c7ec267bbfc9d36676db057658c70887560c4d))

## [0.84.9](https://github.com/minekube/gate/compare/v0.84.8...v0.84.9) (2026-12-14)


### Bug Fixes

* **proxy:** guard backend login completion and response write failures ([#1430](https://github.com/minekube/gate/issues/1430)) ([e17d569](https://github.com/minekube/gate/commit/e17d5694ff85137dda84da459391268ebf994716))

## [0.84.8](https://github.com/minekube/gate/compare/v0.84.7...v0.84.8) (2026-12-14)


### Bug Fixes

* **proxy:** close backend sockets on handshake errors and sync auth session state ([#1428](https://github.com/minekube/gate/issues/1428)) ([e5cbd29](https://github.com/minekube/gate/commit/e5cbd2914441e70abbff32321617229557b9e4fa))

## [0.84.7](https://github.com/minekube/gate/compare/v0.84.6...v0.84.7) (2026-12-14)


### Bug Fixes

* **proxy:** guard shared session id with the player registry lock ([#1426](https://github.com/minekube/gate/issues/1426)) ([3bb8f04](https://github.com/minekube/gate/commit/3bb8f048e51e89c638342dc2a7f25df84dfbfe1f))

## [0.84.6](https://github.com/minekube/gate/compare/v0.84.5...v0.84.6) (2026-12-14)


### Bug Fixes

* **proxy:** snapshot player registry in DisconnectAll and Players ([#1424](https://github.com/minekube/gate/issues/1424)) ([a7d68a4](https://github.com/minekube/gate/commit/a7d68a494ed6151fb8c00bc17ad14806ba3886aa))

## [0.84.5](https://github.com/minekube/gate/compare/v0.84.4...v0.84.5) (2026-12-14)


### Bug Fixes

* **proxy:** synchronize backend listen-phase watcher lifecycle ([#1422](https://github.com/minekube/gate/issues/1422)) ([eb028bd](https://github.com/minekube/gate/commit/eb028bd4ac9be17e5b874eaeb2c4789331bc3aa3))

## [0.84.4](https://github.com/minekube/gate/compare/v0.84.3...v0.84.4) (2026-12-13)


### Bug Fixes

* **bedrock:** keep JSON-decoded port overrides readable, de-flake the managed-port reservation ([#1417](https://github.com/minekube/gate/issues/1417)) ([b0a892e](https://github.com/minekube/gate/commit/b0a892e507149434502a7841cf88b345c1319e89))

## [0.84.3](https://github.com/minekube/gate/compare/v0.84.2...v0.84.3) (2026-12-13)


### Bug Fixes

* **bedrock:** render the managed Geyser transport for the java engine too ([#1415](https://github.com/minekube/gate/issues/1415)) ([0bd4994](https://github.com/minekube/gate/commit/0bd4994d191e54577ec1fbbff5fb894c0840215b))

## [0.84.2](https://github.com/minekube/gate/compare/v0.84.1...v0.84.2) (2026-12-13)


### Bug Fixes

* **bedrock:** pin the managed Geyser transport so the geyserlite 26.70 bump cannot go NetherNet-only ([#1413](https://github.com/minekube/gate/issues/1413)) ([74e46ad](https://github.com/minekube/gate/commit/74e46ad28fa5e74d54aa311e81b64da661672144))

## [0.84.1](https://github.com/minekube/gate/compare/v0.84.0...v0.84.1) (2026-12-13)


### Bug Fixes

* **deps:** update vialite to v0.3.13 ([#1411](https://github.com/minekube/gate/issues/1411)) ([5c12745](https://github.com/minekube/gate/commit/5c12745597e3f775118b5d9c4aed726d10566cc1))

## [0.84.0](https://github.com/minekube/gate/compare/v0.83.4...v0.84.0) (2026-12-08)


### Features

* **java:** support Minecraft 26.4 (protocol 778) ([#1408](https://github.com/minekube/gate/issues/1408)) ([987ad0d](https://github.com/minekube/gate/commit/987ad0d2f595612aeb3f399a5c965d362c55eaa7))

## [0.83.4](https://github.com/minekube/gate/compare/v0.83.3...v0.83.4) (2026-11-30)


### Bug Fixes

* **release:** publish binaries and images without waiting on a macOS runner ([#1405](https://github.com/minekube/gate/issues/1405)) ([2012dc0](https://github.com/minekube/gate/commit/2012dc0fdcf1586105d182cf7c6837714fefb823))

## [0.83.3](https://github.com/minekube/gate/compare/v0.83.2...v0.83.3) (2026-11-30)


### Bug Fixes

* **proxy:** coalesce forwarded backend packets into one socket write per burst ([#1398](https://github.com/minekube/gate/issues/1398)) ([008dde8](https://github.com/minekube/gate/commit/008dde81ff38a1465b3569fcd6dadcab45116101))

## [0.83.2](https://github.com/minekube/gate/compare/v0.83.1...v0.83.2) (2026-11-30)


### Bug Fixes

* **lite:** route Minecraft 26.4 hosts that carry query properties ([#1399](https://github.com/minekube/gate/issues/1399)) ([73a2fa2](https://github.com/minekube/gate/commit/73a2fa2c13dabb6a714f08aa16adca903f63bcb1))

## [0.83.1](https://github.com/minekube/gate/compare/v0.83.0...v0.83.1) (2026-11-30)


### Bug Fixes

* **bedrock:** close the Geyser update temp file before replacing the JAR ([#1396](https://github.com/minekube/gate/issues/1396)) ([02ab7a6](https://github.com/minekube/gate/commit/02ab7a600d3dcbd0d1f645986fd32bf25e85eac5))

## [0.83.0](https://github.com/minekube/gate/compare/v0.82.3...v0.83.0) (2026-11-29)


### Features

* **bedrock:** opt-in backend identity a backend Floodgate can resolve ([5fc466a](https://github.com/minekube/gate/commit/5fc466a0cb8445023c6796f70606ee6da2821991))
* **bedrock:** opt-in backend identity a backend Floodgate can resolve ([fd41aaa](https://github.com/minekube/gate/commit/fd41aaae9817f444a88835bd2589c7053b12ffde)), closes [#1389](https://github.com/minekube/gate/issues/1389)
* **bedrock:** opt-in backend identity a backend Floodgate can resolve ([#1391](https://github.com/minekube/gate/issues/1391)) ([5fc466a](https://github.com/minekube/gate/commit/5fc466a0cb8445023c6796f70606ee6da2821991))

## [0.82.3](https://github.com/minekube/gate/compare/v0.82.2...v0.82.3) (2026-11-22)


### Bug Fixes

* **bedrock:** warn when a dot usernameFormat will be rewritten to an underscore ([#1384](https://github.com/minekube/gate/issues/1384)) ([73351d0](https://github.com/minekube/gate/commit/73351d02ba0b7e986a3f60b69d2eaf429fc7f5c5))

## [0.82.2](https://github.com/minekube/gate/compare/v0.82.1...v0.82.2) (2026-11-22)


### Bug Fixes

* **netmc:** bound the farewell write so a stuck client cannot hold the close ([5798ed8](https://github.com/minekube/gate/commit/5798ed85d3c5b87c03ff14e1bd2081561d28db0a))
* **proxy:** release a registration whose move outlived its budget ([b4aee30](https://github.com/minekube/gate/commit/b4aee308bd30922b8896583e80f3207134f08f1a))
* **proxy:** release registrations a stuck farewell write or a parked move keeps alive ([4ed1db1](https://github.com/minekube/gate/commit/4ed1db107942bf9f51a4583353bae93b286d720c))
* **proxy:** report the budget close through the player connection ([6304c61](https://github.com/minekube/gate/commit/6304c6172f731fe2fbc78fe30e8e6ae4fbad5a2c))

## [0.82.1](https://github.com/minekube/gate/compare/v0.82.0...v0.82.1) (2026-11-22)


### Bug Fixes

* **proxy:** supersede a session that is already being kicked instead of refusing the reconnect ([#1383](https://github.com/minekube/gate/issues/1383)) ([a048d09](https://github.com/minekube/gate/commit/a048d09fc2d7d675525a7eddd96cc14de34fd67b))

## [0.82.0](https://github.com/minekube/gate/compare/v0.81.1...v0.82.0) (2026-11-18)


### Features

* make the backend server brand suffix configurable and overridable per session ([#1381](https://github.com/minekube/gate/issues/1381)) ([e7fe3df](https://github.com/minekube/gate/commit/e7fe3df14f68469434d80df95000ca0f195b6e7c))

## [0.81.1](https://github.com/minekube/gate/compare/v0.81.0...v0.81.1) (2026-11-14)


### Bug Fixes

* **bedrock:** withhold Floodgate plugin messages without backendFloodgate ([#1379](https://github.com/minekube/gate/issues/1379)) ([d84488a](https://github.com/minekube/gate/commit/d84488a0e56da95f942b6e35cf661c3bfb5cb1f3))

## [0.81.0](https://github.com/minekube/gate/compare/v0.80.4...v0.81.0) (2026-11-14)


### Features

* **bedrock:** make the backendFloodgate link-promotion decision visible per join ([#1376](https://github.com/minekube/gate/issues/1376)) ([0bb23a6](https://github.com/minekube/gate/commit/0bb23a62a4b0ae9e2f834dd4ba7187e9b2f4fe81))

## [0.80.4](https://github.com/minekube/gate/compare/v0.80.3...v0.80.4) (2026-11-14)


### Bug Fixes

* **bedrock:** withhold Floodgate plugin messages a backend Floodgate would kick on ([f6159f4](https://github.com/minekube/gate/commit/f6159f4947f02b5627a2e84b9c85def5eb96e097))

## [0.80.3](https://github.com/minekube/gate/compare/v0.80.2...v0.80.3) (2026-11-13)


### Bug Fixes

* **release:** retry only the registry read-after-write race when publishing images, and verify the tags ([#1369](https://github.com/minekube/gate/issues/1369)) ([c4ef299](https://github.com/minekube/gate/commit/c4ef2990922fd80f8b403da241453af83cde62c6))

## [0.80.2](https://github.com/minekube/gate/compare/v0.80.1...v0.80.2) (2026-11-13)


### Bug Fixes

* **gate:** un-scale the connection deadlines, split writeTimeout, and name deadline closes ([#1342](https://github.com/minekube/gate/issues/1342)) ([c4314b3](https://github.com/minekube/gate/commit/c4314b3ca4015fb713f448f3d0b655ffb83c94a2))

## [0.80.1](https://github.com/minekube/gate/compare/v0.80.0...v0.80.1) (2026-11-13)


### Bug Fixes

* **proxy:** deliver a CONFIG-phase backend disconnect and release the player ([#1337](https://github.com/minekube/gate/issues/1337)) ([baceab6](https://github.com/minekube/gate/commit/baceab6f66b51226cfd8e57017a50b4e38d6dd13))

## [0.80.0](https://github.com/minekube/gate/compare/v0.79.1...v0.80.0) (2026-11-13)


### Features

* **netmc:** expose bounded terminal I/O diagnostics ([#1156](https://github.com/minekube/gate/issues/1156)) ([1878ee8](https://github.com/minekube/gate/commit/1878ee895b59111be05c7542f29f3f12192a8d3a))

## [0.79.1](https://github.com/minekube/gate/compare/v0.79.0...v0.79.1) (2026-11-13)


### Bug Fixes

* **geyser:** honor an optional PROXY protocol header on the Geyser listener ([#1278](https://github.com/minekube/gate/issues/1278)) ([3249670](https://github.com/minekube/gate/commit/3249670a519369d3c787dd7c5c95a8a4bc3f410f))
* **proxy:** log rate-limited logins and send the kick reason ([#1295](https://github.com/minekube/gate/issues/1295)) ([1443571](https://github.com/minekube/gate/commit/14435718b92531f205a237e6f73cbc12e400617b))

## [0.79.0](https://github.com/minekube/gate/compare/v0.78.0...v0.79.0) (2026-11-13)


### Features

* **gate:** generate a config file on first start behind --init-config ([#1339](https://github.com/minekube/gate/issues/1339)) ([ab04761](https://github.com/minekube/gate/commit/ab04761e8a06049b96cc30f7a375486081d217f8))

## [0.78.0](https://github.com/minekube/gate/compare/v0.77.1...v0.78.0) (2026-11-11)


### Features

* **config:** make the builtin-command permission refusal message configurable ([#1358](https://github.com/minekube/gate/issues/1358)) ([1e0cc32](https://github.com/minekube/gate/commit/1e0cc32db70cbeda41ad5f717f9be7811140235f))

## [0.77.1](https://github.com/minekube/gate/compare/v0.77.0...v0.77.1) (2026-11-11)


### Bug Fixes

* **ping:** keep unmodeled status members (forgeData/neoforgeData) when re-encoding a ping ([9f7aef8](https://github.com/minekube/gate/commit/9f7aef8f25fa8db0091d4c175ccc23d1759d959c))
* **ping:** keep unmodeled status members when re-encoding a ping ([bf8d7fb](https://github.com/minekube/gate/commit/bf8d7fbbaeb53d61cda1639051a958371cd06199))

## [0.77.0](https://github.com/minekube/gate/compare/v0.76.3...v0.77.0) (2026-11-09)


### Features

* **config:** allow overriding the advertised version name ([de49230](https://github.com/minekube/gate/commit/de49230080ddf2905f24613a6d367379e190fb5a))
* **config:** allow overriding the advertised version name ([4509cc0](https://github.com/minekube/gate/commit/4509cc07dff2f5ebd3dbcff1396fcf0253a9e2d3))

## [0.76.3](https://github.com/minekube/gate/compare/v0.76.2...v0.76.3) (2026-11-07)


### Bug Fixes

* **network:** forward an undecodable backend command tree instead of closing the session ([354190f](https://github.com/minekube/gate/commit/354190f780aaa33ed404454a8890e4d62ababdb5))
* **network:** forward an undecodable backend command tree instead of closing the session ([354190f](https://github.com/minekube/gate/commit/354190f780aaa33ed404454a8890e4d62ababdb5))
* **network:** forward an undecodable backend command tree instead of closing the session ([cb6c9c1](https://github.com/minekube/gate/commit/cb6c9c1857ab0211c1522ff9851fab21ed118412))

## [0.76.2](https://github.com/minekube/gate/compare/v0.76.1...v0.76.2) (2026-11-04)


### Bug Fixes

* **deps:** update geyserlite to v0.7.6 ([#1350](https://github.com/minekube/gate/issues/1350)) ([da65eb5](https://github.com/minekube/gate/commit/da65eb5510ee89146a255f12fffe2ca164cce6d3))

## [0.76.1](https://github.com/minekube/gate/compare/v0.76.0...v0.76.1) (2026-11-04)


### Bug Fixes

* **deps:** update vialite to v0.3.12 ([#1348](https://github.com/minekube/gate/issues/1348)) ([0916ae6](https://github.com/minekube/gate/commit/0916ae662c26b1b1137f429f9c12ad08541ef51e))

## [0.76.0](https://github.com/minekube/gate/compare/v0.75.17...v0.76.0) (2026-11-03)


### Features

* **config:** add config.permissions to grant builtin commands per player ([#1345](https://github.com/minekube/gate/issues/1345)) ([8817fe5](https://github.com/minekube/gate/commit/8817fe526aba7ce0e67f99840f140fdb3648c0b1))

## [0.75.17](https://github.com/minekube/gate/compare/v0.75.16...v0.75.17) (2026-11-01)


### Bug Fixes

* **deps:** update geyserlite to v0.7.5 ([#1338](https://github.com/minekube/gate/issues/1338)) ([37800e9](https://github.com/minekube/gate/commit/37800e96b8f0bdd1e3061de5f6823a7c63827c5b))

## [0.75.16](https://github.com/minekube/gate/compare/v0.75.15...v0.75.16) (2026-10-31)


### Bug Fixes

* **deps:** update geyserlite to v0.7.3 ([#1334](https://github.com/minekube/gate/issues/1334)) ([c70afbd](https://github.com/minekube/gate/commit/c70afbd4b13fe4f52ccd839364c5175160027fe7))

## [0.75.15](https://github.com/minekube/gate/compare/v0.75.14...v0.75.15) (2026-10-31)


### Bug Fixes

* **deps:** update module google.golang.org/grpc to v1.85.0 ([#1331](https://github.com/minekube/gate/issues/1331)) ([c58ad63](https://github.com/minekube/gate/commit/c58ad635635e65d6650e66e330c60c070f42c42d))

## [0.75.14](https://github.com/minekube/gate/compare/v0.75.13...v0.75.14) (2026-10-30)


### Bug Fixes

* **deps:** update module github.com/pires/go-proxyproto to v0.16.0 ([#1329](https://github.com/minekube/gate/issues/1329)) ([f5c4768](https://github.com/minekube/gate/commit/f5c4768a74cc5cf940e68993e2b1d1804bed5f95))

## [0.75.13](https://github.com/minekube/gate/compare/v0.75.12...v0.75.13) (2026-10-30)


### Bug Fixes

* **deps:** update geyserlite to v0.7.2 ([#1327](https://github.com/minekube/gate/issues/1327)) ([41ec0fb](https://github.com/minekube/gate/commit/41ec0fbddbdaded66c8e894feccdbdd064a5284e))

## [0.75.12](https://github.com/minekube/gate/compare/v0.75.11...v0.75.12) (2026-10-30)


### Bug Fixes

* **deps:** update grpc-java monorepo to v1.85.1 ([#1323](https://github.com/minekube/gate/issues/1323)) ([23f12b7](https://github.com/minekube/gate/commit/23f12b7f2a39dfe847acfb335c3778f998d55ab5))

## [0.75.11](https://github.com/minekube/gate/compare/v0.75.10...v0.75.11) (2026-10-30)


### Bug Fixes

* **deps:** update dependency build.buf.gen:minekube_gate_grpc_java to v1.85.1.1.20241118150055.50fffb007499 ([#1321](https://github.com/minekube/gate/issues/1321)) ([b3f9fd8](https://github.com/minekube/gate/commit/b3f9fd856fe687d2813018b12d2ca1869ad0067a))

## [0.75.10](https://github.com/minekube/gate/compare/v0.75.9...v0.75.10) (2026-10-29)


### Bug Fixes

* **bedrock:** drain managed Geyser connection notifications ([#1318](https://github.com/minekube/gate/issues/1318)) ([2867088](https://github.com/minekube/gate/commit/2867088a9b2763360a13b4e31ddeb4741798e619))

## [0.75.9](https://github.com/minekube/gate/compare/v0.75.8...v0.75.9) (2026-10-29)


### Bug Fixes

* **deps:** update module go.minekube.com/vialite to v0.3.11 ([#1313](https://github.com/minekube/gate/issues/1313)) ([3ff38a5](https://github.com/minekube/gate/commit/3ff38a5089373e4e1606454e7c9be33d42891ca2))

## [0.75.8](https://github.com/minekube/gate/compare/v0.75.7...v0.75.8) (2026-10-29)


### Bug Fixes

* **deps:** update module github.com/gookit/color to v1.6.3 ([#1311](https://github.com/minekube/gate/issues/1311)) ([fc5bc22](https://github.com/minekube/gate/commit/fc5bc228798750240e2df5deddfc72b954d96077))

## [0.75.7](https://github.com/minekube/gate/compare/v0.75.6...v0.75.7) (2026-10-29)


### Bug Fixes

* **deps:** update module github.com/gammazero/deque to v1.2.2 ([#1309](https://github.com/minekube/gate/issues/1309)) ([b7e3621](https://github.com/minekube/gate/commit/b7e3621c21d4fb7b4a3edd212c7852d363b3fa41))

## [0.75.6](https://github.com/minekube/gate/compare/v0.75.5...v0.75.6) (2026-10-29)


### Bug Fixes

* **deps:** update module connectrpc.com/connect to v1.21.1 ([#1308](https://github.com/minekube/gate/issues/1308)) ([ee58aea](https://github.com/minekube/gate/commit/ee58aeacb3660fa5dd592284db4dac92f9a1cb5b))

## [0.75.5](https://github.com/minekube/gate/compare/v0.75.4...v0.75.5) (2026-10-28)


### Bug Fixes

* **proxy:** forward uncased config packets to the in-flight backend ([#1305](https://github.com/minekube/gate/issues/1305)) ([eee3cfc](https://github.com/minekube/gate/commit/eee3cfc7485f9fb3477b86859f0c1da2258ea591))

## [0.75.4](https://github.com/minekube/gate/compare/v0.75.3...v0.75.4) (2026-10-27)


### Bug Fixes

* **deps:** update geyserlite to v0.7.1 ([#1299](https://github.com/minekube/gate/issues/1299)) ([bc29a51](https://github.com/minekube/gate/commit/bc29a510225ea60bbc5ffe1fa03bcd1ad3ff2bfb))

## [0.75.3](https://github.com/minekube/gate/compare/v0.75.2...v0.75.3) (2026-10-26)


### Bug Fixes

* **deps:** update geyserlite to v0.7.0 ([#1291](https://github.com/minekube/gate/issues/1291)) ([2e53d23](https://github.com/minekube/gate/commit/2e53d23d438a6e1217040df1b0dc7ef5cd65410e))

## [0.75.2](https://github.com/minekube/gate/compare/v0.75.1...v0.75.2) (2026-10-26)


### Bug Fixes

* **deps:** update geyserlite to v0.6.7 ([#1289](https://github.com/minekube/gate/issues/1289)) ([79fdef3](https://github.com/minekube/gate/commit/79fdef3089cdae964be1f8b5dcb2a15e0e7f6e17))

## [0.75.1](https://github.com/minekube/gate/compare/v0.75.0...v0.75.1) (2026-10-26)


### Bug Fixes

* **docs:** defer browser-only initialization until mount ([5439dd5](https://github.com/minekube/gate/commit/5439dd52fb6cc9a194abeb62f8c65b5e37f4df23))

## [0.75.0](https://github.com/minekube/gate/compare/v0.74.52...v0.75.0) (2026-10-26)


### Features

* **bedrock:** allow an opt-in leading dot in usernames ([6b8ab54](https://github.com/minekube/gate/commit/6b8ab5422943d704a0fc15ece784fd8109d8d671))
* **bedrock:** allow an opt-in leading dot in usernames ([2e99394](https://github.com/minekube/gate/commit/2e9939440c61c5c88c988d6d4b55bae47d4badef))

## [0.74.52](https://github.com/minekube/gate/compare/v0.74.51...v0.74.52) (2026-10-23)


### Bug Fixes

* **deps:** update geyserlite to v0.6.6 ([#1283](https://github.com/minekube/gate/issues/1283)) ([6926cf9](https://github.com/minekube/gate/commit/6926cf9b8ee68739b3f69d530ef116b105134e22))

## [0.74.51](https://github.com/minekube/gate/compare/v0.74.50...v0.74.51) (2026-10-21)


### Bug Fixes

* **deps:** update geyserlite to v0.6.4 ([#1263](https://github.com/minekube/gate/issues/1263)) ([ab6bca8](https://github.com/minekube/gate/commit/ab6bca89f083d2d6191893e6c7322b1b6d6c9781))

## [0.74.50](https://github.com/minekube/gate/compare/v0.74.49...v0.74.50) (2026-10-21)


### Bug Fixes

* **deps:** update module go.minekube.com/vialite to v0.3.10 ([#1276](https://github.com/minekube/gate/issues/1276)) ([f51557a](https://github.com/minekube/gate/commit/f51557a7275a5d4a747be3a5fec872cffd42ae7e))

## [0.74.49](https://github.com/minekube/gate/compare/v0.74.48...v0.74.49) (2026-10-20)


### Bug Fixes

* **vialite:** hand the runtime Gate's loopback allocator for dynamic backend addresses ([#1274](https://github.com/minekube/gate/issues/1274)) ([86c25df](https://github.com/minekube/gate/commit/86c25df2c11da1551d3e69211cab63280d744cb7))

## [0.74.48](https://github.com/minekube/gate/compare/v0.74.47...v0.74.48) (2026-10-20)


### Bug Fixes

* **vialite:** allocate the per-join bridge from one non-ephemeral loopback allocator ([#1272](https://github.com/minekube/gate/issues/1272)) ([57051b9](https://github.com/minekube/gate/commit/57051b9c68ea2dce4d41d07b898eb1a5ca9e5814))

## [0.74.47](https://github.com/minekube/gate/compare/v0.74.46...v0.74.47) (2026-10-20)


### Bug Fixes

* **proxy:** keep and replay the client's config KnownPacks reply ([#1270](https://github.com/minekube/gate/issues/1270)) ([0a4ef61](https://github.com/minekube/gate/commit/0a4ef6104ee655180deb31fa6fa38294e5d3afa6))

## [0.74.46](https://github.com/minekube/gate/compare/v0.74.45...v0.74.46) (2026-10-18)


### Bug Fixes

* **proxy:** do not refuse a reconnect while the previous login is unreaped ([814cc02](https://github.com/minekube/gate/commit/814cc02e795f753a5f198633cd8a5e3f6e7a2b92))
* **proxy:** do not refuse a reconnect while the previous login is unreaped ([67dbc52](https://github.com/minekube/gate/commit/67dbc5283aee6e81494f66246e22fdab386142e0))
* **proxy:** do not refuse a reconnect while the previous login is unreaped ([#1268](https://github.com/minekube/gate/issues/1268)) ([814cc02](https://github.com/minekube/gate/commit/814cc02e795f753a5f198633cd8a5e3f6e7a2b92))

## [0.74.45](https://github.com/minekube/gate/compare/v0.74.44...v0.74.45) (2026-10-18)


### Bug Fixes

* **serverdata:** encode the ping MOTD for the player's protocol ([#1266](https://github.com/minekube/gate/issues/1266)) ([f680a2a](https://github.com/minekube/gate/commit/f680a2ab4dc8b4904daccfb1ba87954657819474))

## [0.74.44](https://github.com/minekube/gate/compare/v0.74.43...v0.74.44) (2026-10-18)


### Bug Fixes

* **nbt:** encode NBT strings as Java modified UTF-8 (emoji MOTD kills the join) ([#1264](https://github.com/minekube/gate/issues/1264)) ([fbcda2b](https://github.com/minekube/gate/commit/fbcda2b345fda90b8c28ba0d128e5ff7ce9f6f92))

## [0.74.43](https://github.com/minekube/gate/compare/v0.74.42...v0.74.43) (2026-10-17)


### Bug Fixes

* **deps:** update geyserlite to v0.6.2 ([#1261](https://github.com/minekube/gate/issues/1261)) ([d07ade8](https://github.com/minekube/gate/commit/d07ade8b0a21e2ac900ecdbc8d43a57b9c3335e0))

## [0.74.42](https://github.com/minekube/gate/compare/v0.74.41...v0.74.42) (2026-10-17)


### Bug Fixes

* **deps:** update geyserlite to v0.6.1 ([#1259](https://github.com/minekube/gate/issues/1259)) ([a96fa41](https://github.com/minekube/gate/commit/a96fa41deef054c4aa71fb602b40a95a20a0db6c))

## [0.74.41](https://github.com/minekube/gate/compare/v0.74.40...v0.74.41) (2026-10-13)


### Bug Fixes

* **deps:** update geyserlite to v0.6.0 ([#1256](https://github.com/minekube/gate/issues/1256)) ([0946b7b](https://github.com/minekube/gate/commit/0946b7b6a1ff6b38576ab6ca6ab5391d4f5b997e))

## [0.74.40](https://github.com/minekube/gate/compare/v0.74.39...v0.74.40) (2026-10-13)


### Bug Fixes

* **brigadier:** map Minecraft 26.3 command argument types ([#1229](https://github.com/minekube/gate/issues/1229)) ([785e704](https://github.com/minekube/gate/commit/785e7043c78f10e6a891d9cfcda270de4be89da7))

## [0.74.39](https://github.com/minekube/gate/compare/v0.74.38...v0.74.39) (2026-10-11)


### Bug Fixes

* **deps:** update module golang.org/x/text to v0.43.0 ([#1252](https://github.com/minekube/gate/issues/1252)) ([ee0c404](https://github.com/minekube/gate/commit/ee0c4044d5f41c148be9f88429ded3454338e00f))

## [0.74.38](https://github.com/minekube/gate/compare/v0.74.37...v0.74.38) (2026-10-11)


### Bug Fixes

* **deps:** update module golang.org/x/sync to v0.24.0 ([#1250](https://github.com/minekube/gate/issues/1250)) ([e3ecafa](https://github.com/minekube/gate/commit/e3ecafa28ce08eadea271b19d86ddbaf5d715211))

## [0.74.37](https://github.com/minekube/gate/compare/v0.74.36...v0.74.37) (2026-10-11)


### Bug Fixes

* **deps:** update module go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp to v0.72.0 ([#1248](https://github.com/minekube/gate/issues/1248)) ([e82d284](https://github.com/minekube/gate/commit/e82d28485eeb4b8f223259dd4968e108b80422ae))

## [0.74.36](https://github.com/minekube/gate/compare/v0.74.35...v0.74.36) (2026-10-10)


### Bug Fixes

* **deps:** update module github.com/prometheus/client_golang to v1.25.0 ([#1245](https://github.com/minekube/gate/issues/1245)) ([bbc0953](https://github.com/minekube/gate/commit/bbc095358994c5f34bd3cb24d29884bd439586c2))

## [0.74.35](https://github.com/minekube/gate/compare/v0.74.34...v0.74.35) (2026-10-10)


### Bug Fixes

* **deps:** update geyserlite to v0.5.32 ([#1244](https://github.com/minekube/gate/issues/1244)) ([33c0f0c](https://github.com/minekube/gate/commit/33c0f0cc0a949baabb818d55559f6b883e2ec636))

## [0.74.34](https://github.com/minekube/gate/compare/v0.74.33...v0.74.34) (2026-10-10)


### Bug Fixes

* **deps:** update module connectrpc.com/otelconnect to v0.12.0 ([#1241](https://github.com/minekube/gate/issues/1241)) ([785eab2](https://github.com/minekube/gate/commit/785eab22c4e17a9a3603fd214524bbcd42911962))

## [0.74.33](https://github.com/minekube/gate/compare/v0.74.32...v0.74.33) (2026-10-10)


### Bug Fixes

* **deps:** update dependency build.buf.gen:minekube_gate_grpc_java to v1.84.2.1.20241118150055.50fffb007499 ([#1239](https://github.com/minekube/gate/issues/1239)) ([88dd132](https://github.com/minekube/gate/commit/88dd13274aaeea369b3665b790f555f10038ee4a))

## [0.74.32](https://github.com/minekube/gate/compare/v0.74.31...v0.74.32) (2026-10-09)


### Bug Fixes

* **deps:** update grpc-java monorepo to v1.84.2 ([#1236](https://github.com/minekube/gate/issues/1236)) ([34c418c](https://github.com/minekube/gate/commit/34c418c8d94d0d0548e97271bb1d89c62e68bd18))

## [0.74.31](https://github.com/minekube/gate/compare/v0.74.30...v0.74.31) (2026-10-09)


### Bug Fixes

* **deps:** update dependency build.buf.gen:minekube_gate_grpc_java to v1.84.1.1.20241118150055.50fffb007499 ([#1234](https://github.com/minekube/gate/issues/1234)) ([dd5d74a](https://github.com/minekube/gate/commit/dd5d74a67e066c2e19190b173ed2a875179d55cd))

## [0.74.30](https://github.com/minekube/gate/compare/v0.74.29...v0.74.30) (2026-10-08)


### Bug Fixes

* **deps:** update module go.minekube.com/vialite to v0.3.8 ([#1228](https://github.com/minekube/gate/issues/1228)) ([ffb5c85](https://github.com/minekube/gate/commit/ffb5c85e0376773c73ed6ebb7ae0c4dae577dec9))

## [0.74.29](https://github.com/minekube/gate/compare/v0.74.28...v0.74.29) (2026-10-08)


### Bug Fixes

* **connect:** enable zero-config managed Bedrock identity handover ([#1231](https://github.com/minekube/gate/issues/1231)) ([653c83e](https://github.com/minekube/gate/commit/653c83e9799b24c6862958d14a55ccf397c05f53))

## [0.74.28](https://github.com/minekube/gate/compare/v0.74.27...v0.74.28) (2026-09-27)


### Bug Fixes

* **netmc:** name the packet that closes a backend connection ([#1221](https://github.com/minekube/gate/issues/1221)) ([0a3f8e7](https://github.com/minekube/gate/commit/0a3f8e7ab87d4a1adb8246f5b3919b94f4498689))

## [0.74.27](https://github.com/minekube/gate/compare/v0.74.26...v0.74.27) (2026-09-27)


### Bug Fixes

* **gate:** read the discovered config file with delete sharing too ([#1218](https://github.com/minekube/gate/issues/1218)) ([0322ec1](https://github.com/minekube/gate/commit/0322ec107698cdd763a564692e2a645df985b090))

## [0.74.26](https://github.com/minekube/gate/compare/v0.74.25...v0.74.26) (2026-09-27)


### Bug Fixes

* **gate:** read config content with delete sharing so a Windows editor's save is not refused ([#1215](https://github.com/minekube/gate/issues/1215)) ([25a1c6f](https://github.com/minekube/gate/commit/25a1c6febb663a221d6383abbf1dc38cf1b4f48c))

## [0.74.25](https://github.com/minekube/gate/compare/v0.74.24...v0.74.25) (2026-09-27)


### Bug Fixes

* **gate:** print the goroutine dump command on the SIGQUIT shutdown line ([#1210](https://github.com/minekube/gate/issues/1210)) ([eafaa5d](https://github.com/minekube/gate/commit/eafaa5dcccc5c5d28af13c51d24794d1846d6d2c))

## [0.74.24](https://github.com/minekube/gate/compare/v0.74.23...v0.74.24) (2026-09-27)


### Bug Fixes

* **deps:** update geyserlite to v0.5.31 ([#1206](https://github.com/minekube/gate/issues/1206)) ([54ea897](https://github.com/minekube/gate/commit/54ea897aafbf2c411cdc93d7d8b85ec3101aa499))

## [0.74.23](https://github.com/minekube/gate/compare/v0.74.22...v0.74.23) (2026-09-27)


### Bug Fixes

* **vialite:** bound and name a dynamic backend the translation bridge cannot reach ([#1205](https://github.com/minekube/gate/issues/1205)) ([8518bd6](https://github.com/minekube/gate/commit/8518bd6b9814dc7f9f7c2e6a632ea68a97c652a7))

## [0.74.22](https://github.com/minekube/gate/compare/v0.74.21...v0.74.22) (2026-09-27)


### Bug Fixes

* **release:** don't let a merged commit's apostrophe stall the release-please auto-merge step ([#1203](https://github.com/minekube/gate/issues/1203)) ([6ed064e](https://github.com/minekube/gate/commit/6ed064e7b596def82d7e875a67ba42ce9e82422b))

## [0.74.21](https://github.com/minekube/gate/compare/v0.74.20...v0.74.21) (2026-09-27)


### Bug Fixes

* **gate:** run Gate's event manager on a race-free wrapper ([#1201](https://github.com/minekube/gate/issues/1201)) ([ea61218](https://github.com/minekube/gate/commit/ea6121888ab872780d8445ba46a5441e6a262579))

## [0.74.20](https://github.com/minekube/gate/compare/v0.74.19...v0.74.20) (2026-09-27)


### Bug Fixes

* **gate:** do not start a Connect runtime after Gate was asked to stop ([#1199](https://github.com/minekube/gate/issues/1199)) ([fb95a13](https://github.com/minekube/gate/commit/fb95a137d6879abd8164469fc32988d52180b651))

## [0.74.19](https://github.com/minekube/gate/compare/v0.74.18...v0.74.19) (2026-09-27)


### Bug Fixes

* **gate:** stop and join the Connect runtime on shutdown and reload ([#1196](https://github.com/minekube/gate/issues/1196)) ([985ed44](https://github.com/minekube/gate/commit/985ed447dcede63e26ebca6bdef9c7040f4a134a))

## [0.74.18](https://github.com/minekube/gate/compare/v0.74.17...v0.74.18) (2026-09-27)


### Bug Fixes

* name a dead ViaLite runtime and a backend that never answers ([#1194](https://github.com/minekube/gate/issues/1194)) ([1f07cf8](https://github.com/minekube/gate/commit/1f07cf848c010d93a3b1272508aa09c3a054a24a))

## [0.74.17](https://github.com/minekube/gate/compare/v0.74.16...v0.74.17) (2026-09-27)


### Bug Fixes

* **deps:** update vialite to v0.3.7 ([#1192](https://github.com/minekube/gate/issues/1192)) ([4151a9b](https://github.com/minekube/gate/commit/4151a9b3bee2f7a5ac7c7ac15119a61dc88c8cbc))

## [0.74.16](https://github.com/minekube/gate/compare/v0.74.15...v0.74.16) (2026-09-26)


### Bug Fixes

* **bedrock:** fail fast when the managed Bedrock UDP port is already in use ([#1190](https://github.com/minekube/gate/issues/1190)) ([189bf79](https://github.com/minekube/gate/commit/189bf7901156ab230cffacfae1b78cc77a8e2d50))

## [0.74.15](https://github.com/minekube/gate/compare/v0.74.14...v0.74.15) (2026-09-26)


### Bug Fixes

* **deps:** update module connectrpc.com/otelconnect to v0.10.0 ([#1187](https://github.com/minekube/gate/issues/1187)) ([23cc482](https://github.com/minekube/gate/commit/23cc4820a23786a02470f88d7a8d69019213e811))

## [0.74.14](https://github.com/minekube/gate/compare/v0.74.13...v0.74.14) (2026-09-26)


### Bug Fixes

* **deps:** update module go.minekube.com/vialite to v0.3.6 ([#1184](https://github.com/minekube/gate/issues/1184)) ([ac3a551](https://github.com/minekube/gate/commit/ac3a551152db477573aa4e2ac031796d10306fde))

## [0.74.13](https://github.com/minekube/gate/compare/v0.74.12...v0.74.13) (2026-09-26)


### Bug Fixes

* **deps:** Update geyserlite to v0.5.30 ([#1181](https://github.com/minekube/gate/issues/1181)) ([667f351](https://github.com/minekube/gate/commit/667f3515193624d08c99df367ce9e42992679b6a))

## [0.74.12](https://github.com/minekube/gate/compare/v0.74.11...v0.74.12) (2026-09-25)


### Bug Fixes

* **via:** document runtime resolution + log the resolved ViaLite runtime ([#1179](https://github.com/minekube/gate/issues/1179)) ([04466a4](https://github.com/minekube/gate/commit/04466a48c362ee43f6c73dc84ba34f9e98c028a1))

## [0.74.11](https://github.com/minekube/gate/compare/v0.74.10...v0.74.11) (2026-09-22)


### Bug Fixes

* **deps:** update geyserlite to v0.5.29 ([#1176](https://github.com/minekube/gate/issues/1176)) ([fe5b4e3](https://github.com/minekube/gate/commit/fe5b4e3bd84c13d9ac4366793aaf9e814c09b985))

## [0.74.10](https://github.com/minekube/gate/compare/v0.74.9...v0.74.10) (2026-09-21)


### Bug Fixes

* **bungeecord:** write the ServerIP port as the unsigned 16-bit value it is ([#1172](https://github.com/minekube/gate/issues/1172)) ([2464457](https://github.com/minekube/gate/commit/24644571eb4d1460175b2ae6bbb5d2933a99c9a7))

## [0.74.9](https://github.com/minekube/gate/compare/v0.74.8...v0.74.9) (2026-09-21)


### Bug Fixes

* **netutil:** reject an out-of-range port instead of wrapping it into a uint16 ([#1168](https://github.com/minekube/gate/issues/1168)) ([63608cd](https://github.com/minekube/gate/commit/63608cd85e08630b06fd2f044869f30ca8f522ed))

## [0.74.8](https://github.com/minekube/gate/compare/v0.74.7...v0.74.8) (2026-09-21)


### Bug Fixes

* **java:** make the login RSA key size configurable (auth.privateKeyBits) and lift the packet bounds that pinned it to 1024 bits ([#1162](https://github.com/minekube/gate/issues/1162)) ([439925e](https://github.com/minekube/gate/commit/439925eecf3195c095ed66e4f2682f495063dc0f))

## [0.74.7](https://github.com/minekube/gate/compare/v0.74.6...v0.74.7) (2026-09-21)


### Bug Fixes

* **java:** read the handshake port as an unsigned 16-bit value ([#1160](https://github.com/minekube/gate/issues/1160)) ([e6cdb95](https://github.com/minekube/gate/commit/e6cdb95fef1253bf16661d536127ffa0f81d863d))

## [0.74.6](https://github.com/minekube/gate/compare/v0.74.5...v0.74.6) (2026-09-19)


### Bug Fixes

* **deps:** update module go.uber.org/atomic to v1.12.0 ([#1138](https://github.com/minekube/gate/issues/1138)) ([c20bc6d](https://github.com/minekube/gate/commit/c20bc6d5b7bbb472c77bc1655e4cde02fb70a47c))

## [0.74.5](https://github.com/minekube/gate/compare/v0.74.4...v0.74.5) (2026-09-19)


### Bug Fixes

* **deps:** update module github.com/pires/go-proxyproto to v0.15.0 ([#907](https://github.com/minekube/gate/issues/907)) ([f2479d9](https://github.com/minekube/gate/commit/f2479d9ff582ec5cb8d1e7327924d581074c9cc8))

## [0.74.4](https://github.com/minekube/gate/compare/v0.74.3...v0.74.4) (2026-09-19)


### Bug Fixes

* **deps:** update module github.com/prometheus/client_golang to v1.24.1 ([#1049](https://github.com/minekube/gate/issues/1049)) ([1e7152f](https://github.com/minekube/gate/commit/1e7152f366fe9423d01b1b2a6f8190686211237b))

## [0.74.3](https://github.com/minekube/gate/compare/v0.74.2...v0.74.3) (2026-09-19)


### Bug Fixes

* **deps:** update module go.minekube.com/vialite to v0.3.1 ([#1149](https://github.com/minekube/gate/issues/1149)) ([b64b716](https://github.com/minekube/gate/commit/b64b71616a87f7b8fa87d72f63189c91f0640394))

## [0.74.2](https://github.com/minekube/gate/compare/v0.74.1...v0.74.2) (2026-09-19)


### Bug Fixes

* **ci:** run gohawk on a pinned Go 1.27 toolchain and guard pinned tool toolchains ([#1145](https://github.com/minekube/gate/issues/1145)) ([3b43a98](https://github.com/minekube/gate/commit/3b43a98e04e46b241907a89a51b419d3911710f2))

## [0.74.1](https://github.com/minekube/gate/compare/v0.74.0...v0.74.1) (2026-09-19)


### Bug Fixes

* **deps:** refresh the vulnerable dependency set (grpc 1.84.0, x/net 0.59.0, x/image 0.46.0, otel exporters 1.46.0, docs/example lockfiles) ([#1144](https://github.com/minekube/gate/issues/1144)) ([b5d23f0](https://github.com/minekube/gate/commit/b5d23f0b298e4bf626e6c13995b3af9c6c1ca4d7))

## [0.74.0](https://github.com/minekube/gate/compare/v0.73.14...v0.74.0) (2026-09-18)


### Features

* add Minecraft 26.3 (protocol 777) support + fail-closed unknown-protocol handling ([#1139](https://github.com/minekube/gate/issues/1139)) ([37e1c80](https://github.com/minekube/gate/commit/37e1c80370f30e755495c989855845dae7909440))

## [0.73.14](https://github.com/minekube/gate/compare/v0.73.13...v0.73.14) (2026-09-18)


### Bug Fixes

* **deps:** update dependency com.google.protobuf:protobuf-java to v4.36.2 ([#1135](https://github.com/minekube/gate/issues/1135)) ([8cd6a87](https://github.com/minekube/gate/commit/8cd6a877bb8676e11fbc021c92932402f8b67920))

## [0.73.13](https://github.com/minekube/gate/compare/v0.73.12...v0.73.13) (2026-09-13)


### Bug Fixes

* **proxy:** block reserved names for unauthenticated offline identities ([#1116](https://github.com/minekube/gate/issues/1116)) ([8532ded](https://github.com/minekube/gate/commit/8532dedd3d679788f277772ce12c28554b0f151d)), closes [#1113](https://github.com/minekube/gate/issues/1113)

## [0.73.12](https://github.com/minekube/gate/compare/v0.73.11...v0.73.12) (2026-09-13)


### Bug Fixes

* **proxy:** keep accepted-connection wrappers transparent to interface probing ([#1111](https://github.com/minekube/gate/issues/1111)) ([c0bd031](https://github.com/minekube/gate/commit/c0bd03134edf73503e0c7e240e30962b336d2edb)), closes [#1081](https://github.com/minekube/gate/issues/1081)

## [0.73.11](https://github.com/minekube/gate/compare/v0.73.10...v0.73.11) (2026-09-13)


### Bug Fixes

* **deps:** update module github.com/go-faker/faker/v4 to v4.12.0 ([#1109](https://github.com/minekube/gate/issues/1109)) ([456cfcc](https://github.com/minekube/gate/commit/456cfcc7f6cd5a8e8f61cc12aeb2a67f24496b6d))

## [0.73.10](https://github.com/minekube/gate/compare/v0.73.9...v0.73.10) (2026-09-10)


### Bug Fixes

* **deps:** update geyserlite to v0.5.27 ([#1101](https://github.com/minekube/gate/issues/1101)) ([2af824b](https://github.com/minekube/gate/commit/2af824b47394b7c7ffc03b9dc7fa4511e502cb7b))

## [0.73.9](https://github.com/minekube/gate/compare/v0.73.8...v0.73.9) (2026-09-10)


### Bug Fixes

* **deps:** update module golang.org/x/time to v0.16.0 ([#1095](https://github.com/minekube/gate/issues/1095)) ([a5c205e](https://github.com/minekube/gate/commit/a5c205e09d355dcf4b58ece2f3d1e03870a4de3d))

## [0.73.8](https://github.com/minekube/gate/compare/v0.73.7...v0.73.8) (2026-09-10)


### Bug Fixes

* **deps:** update module golang.org/x/text to v0.42.0 ([#1094](https://github.com/minekube/gate/issues/1094)) ([9683664](https://github.com/minekube/gate/commit/96836649053ad0edd688c4999bd6f8916b072556))

## [0.73.7](https://github.com/minekube/gate/compare/v0.73.6...v0.73.7) (2026-09-09)


### Bug Fixes

* **deps:** update module connectrpc.com/connect to v1.21.0 ([#1090](https://github.com/minekube/gate/issues/1090)) ([26b3280](https://github.com/minekube/gate/commit/26b3280d0cccaa7f1b4d06852910655570654cb3))

## [0.73.6](https://github.com/minekube/gate/compare/v0.73.5...v0.73.6) (2026-09-09)


### Bug Fixes

* **deps:** update module buf.build/gen/go/minekube/gate/connectrpc/go to v1.21.0-20250516132630-2a0c7768e191.1 ([#1089](https://github.com/minekube/gate/issues/1089)) ([8e200bb](https://github.com/minekube/gate/commit/8e200bba268a3c96c30af8abd8fd810193733755))

## [0.73.5](https://github.com/minekube/gate/compare/v0.73.4...v0.73.5) (2026-09-08)


### Bug Fixes

* **deps:** update module golang.org/x/sync to v0.23.0 ([#1009](https://github.com/minekube/gate/issues/1009)) ([7f44c40](https://github.com/minekube/gate/commit/7f44c40c4d0ed83b803acb6105ad5bc7f482cdee))

## [0.73.4](https://github.com/minekube/gate/compare/v0.73.3...v0.73.4) (2026-09-05)


### Bug Fixes

* **deps:** update module golang.org/x/time to v0.15.0 ([#1010](https://github.com/minekube/gate/issues/1010)) ([a8e2677](https://github.com/minekube/gate/commit/a8e26774b9e47de69e84254422d16da37da227bf))

## [0.73.3](https://github.com/minekube/gate/compare/v0.73.2...v0.73.3) (2026-09-05)


### Bug Fixes

* **deps:** update module golang.org/x/text to v0.41.0 ([#1013](https://github.com/minekube/gate/issues/1013)) ([c8bf2b6](https://github.com/minekube/gate/commit/c8bf2b6c654a41edbe9a28d058fe42ae81c79de6))

## [0.73.2](https://github.com/minekube/gate/compare/v0.73.1...v0.73.2) (2026-09-05)


### Bug Fixes

* **deps:** update module github.com/go-faker/faker/v4 to v4.11.0 ([#1005](https://github.com/minekube/gate/issues/1005)) ([c24102b](https://github.com/minekube/gate/commit/c24102b7035d68f055eb82a6c916a10b79ee4b87))

## [0.73.1](https://github.com/minekube/gate/compare/v0.73.0...v0.73.1) (2026-09-05)


### Bug Fixes

* **deps:** update dependency build.buf.gen:minekube_gate_grpc_java to v1.84.0.2.20241118150055.50fffb007499 ([#1052](https://github.com/minekube/gate/issues/1052)) ([f14ceae](https://github.com/minekube/gate/commit/f14ceae747d992fa5aeb3aa15b17a8040b4b1ea6))

## [0.73.0](https://github.com/minekube/gate/compare/v0.72.6...v0.73.0) (2026-09-05)


### Features

* scope offline username blacklist to Connect ([#1069](https://github.com/minekube/gate/issues/1069)) ([8a45711](https://github.com/minekube/gate/commit/8a45711b547fbe6b5033c525119dc77e463a377f))

## [0.72.6](https://github.com/minekube/gate/compare/v0.72.5...v0.72.6) (2026-09-04)


### Bug Fixes

* **bedrock:** fail closed when managed listener exits ([#1063](https://github.com/minekube/gate/issues/1063)) ([67ec00d](https://github.com/minekube/gate/commit/67ec00dd6445d64b4a2d5a8dc9b43c50ea519bc5))

## [0.72.5](https://github.com/minekube/gate/compare/v0.72.4...v0.72.5) (2026-09-04)


### Bug Fixes

* **deps:** update module buf.build/gen/go/minekube/gate/protocolbuffers/go to v1.36.12-20250516132630-2a0c7768e191.2 ([#1059](https://github.com/minekube/gate/issues/1059)) ([53fbbc8](https://github.com/minekube/gate/commit/53fbbc8fba980d0f772a99425e8fdb007923be7f))

## [0.72.4](https://github.com/minekube/gate/compare/v0.72.3...v0.72.4) (2026-09-03)


### Bug Fixes

* **deps:** update grpc-java monorepo to v1.84.0 ([#1047](https://github.com/minekube/gate/issues/1047)) ([ca49f73](https://github.com/minekube/gate/commit/ca49f7302b62089b887c0742465531195ad1d54f))

## [0.72.3](https://github.com/minekube/gate/compare/v0.72.2...v0.72.3) (2026-09-03)


### Bug Fixes

* **deps:** update module github.com/prometheus/client_model to v0.6.3 ([#1054](https://github.com/minekube/gate/issues/1054)) ([958cc29](https://github.com/minekube/gate/commit/958cc29a51aaa2d71f50113b1c88cd7c02cb3764))

## [0.72.2](https://github.com/minekube/gate/compare/v0.72.1...v0.72.2) (2026-09-03)


### Bug Fixes

* **connect:** back off watch 401s with recoverable cold probes ([#976](https://github.com/minekube/gate/issues/976)) ([3b877c1](https://github.com/minekube/gate/commit/3b877c17e4bcbe0c59e008731135d3439735942d))

## [0.72.1](https://github.com/minekube/gate/compare/v0.72.0...v0.72.1) (2026-09-03)


### Bug Fixes

* **deps:** Update geyserlite to v0.5.26 ([#990](https://github.com/minekube/gate/issues/990)) ([078355b](https://github.com/minekube/gate/commit/078355be658d094de4ce2547eeb4058c0fb92e0e))

## [0.72.0](https://github.com/minekube/gate/compare/v0.71.16...v0.72.0) (2026-09-02)


### Features

* **telemetry:** observe privacy-safe Java connection bytes ([#1045](https://github.com/minekube/gate/issues/1045)) ([10e7c0e](https://github.com/minekube/gate/commit/10e7c0e83f3d6070cec8a64bdb52ff9209214723))

## [0.71.16](https://github.com/minekube/gate/compare/v0.71.15...v0.71.16) (2026-09-02)


### Bug Fixes

* **java:** block unsafe offline usernames ([#1041](https://github.com/minekube/gate/issues/1041)) ([5cbb170](https://github.com/minekube/gate/commit/5cbb170a590c9507203d683ce32783d662736ed4))

## [0.71.15](https://github.com/minekube/gate/compare/v0.71.14...v0.71.15) (2026-09-01)


### Bug Fixes

* **deps:** update dependency com.google.protobuf:protobuf-java to v4.36.1 ([#1032](https://github.com/minekube/gate/issues/1032)) ([156ff90](https://github.com/minekube/gate/commit/156ff9026eda4c1c1d2e197ef0418137595f37e8))

## [0.71.14](https://github.com/minekube/gate/compare/v0.71.13...v0.71.14) (2026-09-01)


### Bug Fixes

* **deps:** update module github.com/fsnotify/fsnotify to v1.10.1 ([#1004](https://github.com/minekube/gate/issues/1004)) ([6e493ef](https://github.com/minekube/gate/commit/6e493ef3a20ad58480f8772cb03f8e62e9e08e69))

## [0.71.13](https://github.com/minekube/gate/compare/v0.71.12...v0.71.13) (2026-08-31)


### Bug Fixes

* **deps:** update grpc-java monorepo to v1.83.1 ([#1003](https://github.com/minekube/gate/issues/1003)) ([d6fcf88](https://github.com/minekube/gate/commit/d6fcf8823522d27da7946f101f41c7a93e23a9b2))

## [0.71.12](https://github.com/minekube/gate/compare/v0.71.11...v0.71.12) (2026-08-31)


### Bug Fixes

* **deps:** update dependency com.google.protobuf:protobuf-java to v4.36.0 ([#1002](https://github.com/minekube/gate/issues/1002)) ([3583c11](https://github.com/minekube/gate/commit/3583c1134da4ef287bd44968212098e35c58b7ea))

## [0.71.11](https://github.com/minekube/gate/compare/v0.71.10...v0.71.11) (2026-08-31)


### Bug Fixes

* **deps:** update dependency build.buf.gen:minekube_gate_grpc_java to v1.83.1.1.20241118150055.50fffb007499 ([#1001](https://github.com/minekube/gate/issues/1001)) ([62ce7c5](https://github.com/minekube/gate/commit/62ce7c5b40b23f324c266354283ac3eced63a1ea))

## [0.71.10](https://github.com/minekube/gate/compare/v0.71.9...v0.71.10) (2026-08-29)


### Bug Fixes

* **deps:** update module google.golang.org/protobuf to v1.36.12 ([#993](https://github.com/minekube/gate/issues/993)) ([9a8f9cf](https://github.com/minekube/gate/commit/9a8f9cff31c9932ad4e3c487c08ddaae2e6c8a23))

## [0.71.9](https://github.com/minekube/gate/compare/v0.71.8...v0.71.9) (2026-08-29)


### Bug Fixes

* **deps:** update module go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp to v0.71.0 ([#1008](https://github.com/minekube/gate/issues/1008)) ([a1d71da](https://github.com/minekube/gate/commit/a1d71daf30d5e8c95951d775319a18ebfbd1c4c5))

## [0.71.8](https://github.com/minekube/gate/compare/v0.71.7...v0.71.8) (2026-08-29)


### Bug Fixes

* **deps:** update module github.com/go-logr/logr to v1.4.4 ([#992](https://github.com/minekube/gate/issues/992)) ([870727d](https://github.com/minekube/gate/commit/870727da2e8794686db2322000acb02e198351a4))

## [0.71.7](https://github.com/minekube/gate/compare/v0.71.6...v0.71.7) (2026-08-29)


### Bug Fixes

* **deps:** update module buf.build/gen/go/minekube/gate/protocolbuffers/go to v1.36.12-20250516132630-2a0c7768e191.1 ([#991](https://github.com/minekube/gate/issues/991)) ([3366ecb](https://github.com/minekube/gate/commit/3366ecb61940c2f1ce3a46df5fbbfe993a437985))

## [0.71.6](https://github.com/minekube/gate/compare/v0.71.5...v0.71.6) (2026-08-28)


### Bug Fixes

* **deps:** update geyserlite to v0.5.24 ([#995](https://github.com/minekube/gate/issues/995)) ([759d1b1](https://github.com/minekube/gate/commit/759d1b16818ea7a30251e4bb360867179c7b00fb))

## [0.71.5](https://github.com/minekube/gate/compare/v0.71.4...v0.71.5) (2026-08-28)


### Bug Fixes

* **ci:** sequence moxy bump after verified release publish ([#983](https://github.com/minekube/gate/issues/983)) ([68e0e2e](https://github.com/minekube/gate/commit/68e0e2e9e9b8c0ed5d850178e834dd38aac91a54))
* **ci:** sequence moxy bump after verified release publish ([#983](https://github.com/minekube/gate/issues/983)) ([68e0e2e](https://github.com/minekube/gate/commit/68e0e2e9e9b8c0ed5d850178e834dd38aac91a54))

## [0.71.4](https://github.com/minekube/gate/compare/v0.71.3...v0.71.4) (2026-08-28)


### Bug Fixes

* **deps:** Update geyserlite to v0.5.22 ([#982](https://github.com/minekube/gate/issues/982)) ([7244b2e](https://github.com/minekube/gate/commit/7244b2e71f2e22053eecb5be7913c97c667f3e15))

## [0.71.3](https://github.com/minekube/gate/compare/v0.71.2...v0.71.3) (2026-08-17)


### Bug Fixes

* **bedrock:** apply linked Floodgate Java identity on the direct listener ([#977](https://github.com/minekube/gate/issues/977)) ([fc908de](https://github.com/minekube/gate/commit/fc908de35dec6a17a14a859c01de1f32fbca1449))

## [0.71.2](https://github.com/minekube/gate/compare/v0.71.1...v0.71.2) (2026-08-13)


### Bug Fixes

* **deps:** update geyserlite to v0.5.11 ([#973](https://github.com/minekube/gate/issues/973)) ([2248a22](https://github.com/minekube/gate/commit/2248a22ec4deba9dfa5821edd24ac2ba32063a2c))

## [0.71.1](https://github.com/minekube/gate/compare/v0.71.0...v0.71.1) (2026-08-07)


### Bug Fixes

* **bedrock:** current-client production compatibility ([#967](https://github.com/minekube/gate/issues/967)) ([2095355](https://github.com/minekube/gate/commit/209535567dc854f004e902ca045cf86ceb78e539))

## [0.71.0](https://github.com/minekube/gate/compare/v0.70.2...v0.71.0) (2026-08-04)


### Features

* **connect:** consume frozen Bedrock principal v2 and remove raw-identity logging ([#961](https://github.com/minekube/gate/issues/961)) ([e89634a](https://github.com/minekube/gate/commit/e89634ad4590f31fbfbf5839a667ae15844d4ad0))

## [0.70.2](https://github.com/minekube/gate/compare/v0.70.1...v0.70.2) (2026-08-04)


### Bug Fixes

* **reload:** allow Windows atomic config replacement during fingerprinting ([#959](https://github.com/minekube/gate/issues/959)) ([523fbe4](https://github.com/minekube/gate/commit/523fbe41dcb1bc90a457c8778995e7ccb761d031))

## [0.70.1](https://github.com/minekube/gate/compare/v0.70.0...v0.70.1) (2026-08-01)


### Bug Fixes

* **chat:** normalize compact show_text hover components for NBT ([#956](https://github.com/minekube/gate/issues/956)) ([d425c73](https://github.com/minekube/gate/commit/d425c7372b79dc9d32a629a6c7a3c56b8545bf8d))

## [0.70.0](https://github.com/minekube/gate/compare/v0.69.1...v0.70.0) (2026-07-30)


### Features

* **api:** add versioned config management and narrow Gate HTTP API ([acb2a5b](https://github.com/minekube/gate/commit/acb2a5b4446ce13678ebddcfed8a2b88324c4abf))
* **api:** apply config with versioned merge patches ([605e7b2](https://github.com/minekube/gate/commit/605e7b2f9600d1a32f77e43a58cbfa24c862ad32))


### Bug Fixes

* **config:** preserve durations in API YAML round trips ([b472344](https://github.com/minekube/gate/commit/b472344a5c3ee8fb60c1c5ffe4fd12aa1e576f1a))

## [0.69.1](https://github.com/minekube/gate/compare/v0.69.0...v0.69.1) (2026-07-30)


### Bug Fixes

* **proxy:** close open bundles before configuration switch ([#949](https://github.com/minekube/gate/issues/949)) ([3382556](https://github.com/minekube/gate/commit/3382556b2befb885129d28e1ddb030b47d3fdb24))

## [0.69.0](https://github.com/minekube/gate/compare/v0.68.33...v0.69.0) (2026-07-30)


### Features

* **gate:** add transactional live reload for Java Lite configs ([#947](https://github.com/minekube/gate/issues/947)) ([f7e37ea](https://github.com/minekube/gate/commit/f7e37ea2784374a00d259593abdbbac5012ceedd))

## [0.68.33](https://github.com/minekube/gate/compare/v0.68.32...v0.68.33) (2026-07-27)


### Bug Fixes

* repair asset-less releases safely ([#941](https://github.com/minekube/gate/issues/941)) ([00b11db](https://github.com/minekube/gate/commit/00b11dbdc1dea88b9de10b1ffaa99317324b7f28))

## [0.68.32](https://github.com/minekube/gate/compare/v0.68.31...v0.68.32) (2026-07-27)


### Bug Fixes

* **addrquota:** bucket IPv6 rate limits at /64 ([#938](https://github.com/minekube/gate/issues/938)) ([81996b9](https://github.com/minekube/gate/commit/81996b9b3fa210f5443e31f02d8945ea812fe24d))

## [0.68.31](https://github.com/minekube/gate/compare/v0.68.30...v0.68.31) (2026-07-26)


### Bug Fixes

* **proxy:** restrict PROXY protocol headers to trusted upstreams ([#936](https://github.com/minekube/gate/issues/936)) ([25c2680](https://github.com/minekube/gate/commit/25c2680008cf96008d8e42e8670ce73ec0861b87))

## [0.68.30](https://github.com/minekube/gate/compare/v0.68.29...v0.68.30) (2026-07-26)


### Bug Fixes

* **codec:** raise packet frame cap to vanilla's 2^21-1 ([#931](https://github.com/minekube/gate/issues/931)) ([0b71907](https://github.com/minekube/gate/commit/0b71907c08b75930581ccc816ca5d9f7f149bdaf)), closes [#930](https://github.com/minekube/gate/issues/930) [#587](https://github.com/minekube/gate/issues/587)
* **config:** warn about ignored Lite mode settings ([#933](https://github.com/minekube/gate/issues/933)) ([19aa236](https://github.com/minekube/gate/commit/19aa2360436feb485271078f141dcf4d427de1c2))
* **deps:** Update geyserlite to v0.4.9 ([#909](https://github.com/minekube/gate/issues/909)) ([2a25453](https://github.com/minekube/gate/commit/2a25453eb96413460a3dbde9ce773409f52989d8))
* **forge:** append modern forge token to backend handshake host ([#934](https://github.com/minekube/gate/issues/934)) ([88c0ac0](https://github.com/minekube/gate/commit/88c0ac08f6664b891c75fe22f262d004742573e6)), closes [#928](https://github.com/minekube/gate/issues/928)

## [0.68.29](https://github.com/minekube/gate/compare/v0.68.28...v0.68.29) (2026-07-25)


### Bug Fixes

* **deps:** update module google.golang.org/grpc to v1.82.1 [security] ([#924](https://github.com/minekube/gate/issues/924)) ([b106015](https://github.com/minekube/gate/commit/b10601557ffffa9768fe3132375e0301af68f814))

## [0.68.28](https://github.com/minekube/gate/compare/v0.68.27...v0.68.28) (2026-07-24)


### Bug Fixes

* **java:** prevent chat acknowledgement desync across commands ([#922](https://github.com/minekube/gate/issues/922)) ([40dd8a9](https://github.com/minekube/gate/commit/40dd8a97fc3da9eebea5d01906ccf779de1d2e47))

## [0.68.27](https://github.com/minekube/gate/compare/v0.68.26...v0.68.27) (2026-07-19)


### Bug Fixes

* **deps:** update golang.org/x/exp digest to c48552f ([#695](https://github.com/minekube/gate/issues/695)) ([e04e3da](https://github.com/minekube/gate/commit/e04e3da44608a814cead64be42bee6b555517b5a))
* **java:** log status response write failures ([#886](https://github.com/minekube/gate/issues/886)) ([2e999bb](https://github.com/minekube/gate/commit/2e999bb7de6f173d20e0972cb861757712ed8e5e))
* **java:** preserve Lite status cache expiry ([#916](https://github.com/minekube/gate/issues/916)) ([e9fa009](https://github.com/minekube/gate/commit/e9fa009e243dc71b190b410bba602a29b4ccdac5))
* **java:** reduce status response log churn ([#910](https://github.com/minekube/gate/issues/910)) ([aa50f2a](https://github.com/minekube/gate/commit/aa50f2aced06b36a8faed479aa093c2b43960cfc))
* **java:** skip stale Via bridge requests on retry ([#911](https://github.com/minekube/gate/issues/911)) ([a5fbfbb](https://github.com/minekube/gate/commit/a5fbfbb59eb8e0bee5a138c4bf7abd23f79d4aeb))

## [0.68.26](https://github.com/minekube/gate/compare/v0.68.25...v0.68.26) (2026-07-05)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.68.25 ([#905](https://github.com/minekube/gate/issues/905)) ([9dde0ac](https://github.com/minekube/gate/commit/9dde0accd1d0ee0f62288dcb0fc974fd7786492e))

## [0.68.25](https://github.com/minekube/gate/compare/v0.68.24...v0.68.25) (2026-07-03)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.68.24 ([#902](https://github.com/minekube/gate/issues/902)) ([1768bd1](https://github.com/minekube/gate/commit/1768bd1a05d8ec99bb0eee0e64a7d919653378d0))

## [0.68.24](https://github.com/minekube/gate/compare/v0.68.23...v0.68.24) (2026-07-03)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.68.23 ([#899](https://github.com/minekube/gate/issues/899)) ([6e2db65](https://github.com/minekube/gate/commit/6e2db65602851fc1c745938768821b9fe828bb78))

## [0.68.23](https://github.com/minekube/gate/compare/v0.68.22...v0.68.23) (2026-07-02)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.68.22 ([#896](https://github.com/minekube/gate/issues/896)) ([99e5bde](https://github.com/minekube/gate/commit/99e5bde347d77b22d9198d5c01a3d8e98d4e3723))

## [0.68.22](https://github.com/minekube/gate/compare/v0.68.21...v0.68.22) (2026-07-02)


### Bug Fixes

* queue config plugin messages during backend login ([ccc6212](https://github.com/minekube/gate/commit/ccc62121c3bb1b084148e65341d8d69a3a34320c))

## [0.68.21](https://github.com/minekube/gate/compare/v0.68.20...v0.68.21) (2026-07-02)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.68.20 ([#888](https://github.com/minekube/gate/issues/888)) ([e9a0ac5](https://github.com/minekube/gate/commit/e9a0ac50f36e85604432a81140f5c27ec5047f1d))

## [0.68.20](https://github.com/minekube/gate/compare/v0.68.19...v0.68.20) (2026-07-01)


### Bug Fixes

* **deps:** update module github.com/pires/go-proxyproto to v0.13.0 ([#883](https://github.com/minekube/gate/issues/883)) ([bc88136](https://github.com/minekube/gate/commit/bc88136f27018b7d162cc9b869dd2d8a31235498))

## [0.68.19](https://github.com/minekube/gate/compare/v0.68.18...v0.68.19) (2026-07-01)


### Bug Fixes

* **java:** ignore untracked modern resource pack responses ([a653b71](https://github.com/minekube/gate/commit/a653b7124298b0b7c36f06efd5c3e1d7224938b0))
* **java:** ignore untracked modern resource pack responses ([95cb756](https://github.com/minekube/gate/commit/95cb75688e051be9b090c354c64c2a094bd08d5a))

## [0.68.18](https://github.com/minekube/gate/compare/v0.68.17...v0.68.18) (2026-07-01)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.68.17 ([#881](https://github.com/minekube/gate/issues/881)) ([47b4ec8](https://github.com/minekube/gate/commit/47b4ec823ab6cbbc16ed94cb718d647d537942dc))

## [0.68.17](https://github.com/minekube/gate/compare/v0.68.16...v0.68.17) (2026-06-30)


### Bug Fixes

* **deps:** update module golang.org/x/text to v0.38.0 ([#879](https://github.com/minekube/gate/issues/879)) ([089e4be](https://github.com/minekube/gate/commit/089e4be75e9dd2d7c36281c29a73a222e2ca2e0f))

## [0.68.16](https://github.com/minekube/gate/compare/v0.68.15...v0.68.16) (2026-06-30)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.68.15 ([#877](https://github.com/minekube/gate/issues/877)) ([12d85a4](https://github.com/minekube/gate/commit/12d85a41837076cc5353e77353a128be9fd23370))

## [0.68.15](https://github.com/minekube/gate/compare/v0.68.14...v0.68.15) (2026-06-30)


### Bug Fixes

* **deps:** Update geyserlite to v0.3.17 ([#874](https://github.com/minekube/gate/issues/874)) ([1494394](https://github.com/minekube/gate/commit/14943941a7c4f26d823f41fb23e62877ce6b88f9))
* **deps:** update module go.minekube.com/gate to v0.68.14 ([#871](https://github.com/minekube/gate/issues/871)) ([b2f3158](https://github.com/minekube/gate/commit/b2f31583c9c8fed5f9eb8cdd97767001f71de397))

## [0.68.14](https://github.com/minekube/gate/compare/v0.68.13...v0.68.14) (2026-06-29)


### Bug Fixes

* skip ViaLite for matching dynamic backend protocol ([27db687](https://github.com/minekube/gate/commit/27db687c010383013ea106111a32340ae7a5e4ad))

## [0.68.13](https://github.com/minekube/gate/compare/v0.68.12...v0.68.13) (2026-06-29)


### Bug Fixes

* **deps:** update module golang.org/x/sync to v0.21.0 ([#865](https://github.com/minekube/gate/issues/865)) ([273b542](https://github.com/minekube/gate/commit/273b542897d3a6c2d051dc60ce47479436739581))

## [0.68.12](https://github.com/minekube/gate/compare/v0.68.11...v0.68.12) (2026-06-28)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.68.11 ([#863](https://github.com/minekube/gate/issues/863)) ([3d80eb0](https://github.com/minekube/gate/commit/3d80eb041626b15798412862e4636d9a2c6dfb2d))

## [0.68.11](https://github.com/minekube/gate/compare/v0.68.10...v0.68.11) (2026-06-28)


### Bug Fixes

* **deps:** update module go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp to v0.69.0 ([#861](https://github.com/minekube/gate/issues/861)) ([8033c48](https://github.com/minekube/gate/commit/8033c4898a2150dc03f1a02035f6dda9e0e7118b))

## [0.68.10](https://github.com/minekube/gate/compare/v0.68.9...v0.68.10) (2026-06-28)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.68.9 ([#856](https://github.com/minekube/gate/issues/856)) ([dc6f1aa](https://github.com/minekube/gate/commit/dc6f1aa473fbde53fed562e6bdbfcbac4493b5f6))

## [0.68.9](https://github.com/minekube/gate/compare/v0.68.8...v0.68.9) (2026-06-28)


### Bug Fixes

* **deps:** update module github.com/go-faker/faker/v4 to v4.9.0 ([#853](https://github.com/minekube/gate/issues/853)) ([9859b14](https://github.com/minekube/gate/commit/9859b140eb9f0aca6ac28813cedfb14039ceac48))

## [0.68.8](https://github.com/minekube/gate/compare/v0.68.7...v0.68.8) (2026-06-28)


### Bug Fixes

* **deps:** update geyserlite to v0.3.16 ([#850](https://github.com/minekube/gate/issues/850)) ([5803dcf](https://github.com/minekube/gate/commit/5803dcfa2c433f7bec1d8c8e167783f313ce5050))

## [0.68.7](https://github.com/minekube/gate/compare/v0.68.6...v0.68.7) (2026-06-28)


### Bug Fixes

* **deps:** update module go.minekube.com/common to v0.4.0 ([#848](https://github.com/minekube/gate/issues/848)) ([87d0c2b](https://github.com/minekube/gate/commit/87d0c2b5a2335709c868dff8f95b8df67aa9f576))

## [0.68.6](https://github.com/minekube/gate/compare/v0.68.5...v0.68.6) (2026-06-27)


### Bug Fixes

* **deps:** Update geyserlite to v0.3.15 ([#813](https://github.com/minekube/gate/issues/813)) ([36fc507](https://github.com/minekube/gate/commit/36fc507c40aad62ae921c85e9ebbff32f5669a0c))

## [0.68.5](https://github.com/minekube/gate/compare/v0.68.4...v0.68.5) (2026-06-26)


### Bug Fixes

* **deps:** update dependency com.google.protobuf:protobuf-java to v4.35.1 ([#842](https://github.com/minekube/gate/issues/842)) ([a236e18](https://github.com/minekube/gate/commit/a236e18e69e6144717c93b9bf1eca82a10c62ec0))

## [0.68.4](https://github.com/minekube/gate/compare/v0.68.3...v0.68.4) (2026-06-26)


### Bug Fixes

* **deps:** update vialite to v0.3.0 ([#843](https://github.com/minekube/gate/issues/843)) ([40e7e00](https://github.com/minekube/gate/commit/40e7e0044fca39a6b66a4aca791846d2bcb94efc))

## [0.68.3](https://github.com/minekube/gate/compare/v0.68.2...v0.68.3) (2026-06-26)


### Bug Fixes

* **deps:** update grpc-java monorepo to v1.82.1 ([#836](https://github.com/minekube/gate/issues/836)) ([f987505](https://github.com/minekube/gate/commit/f987505c4e0bb77e72ca349f38c71631cc9fdecb))

## [0.68.2](https://github.com/minekube/gate/compare/v0.68.1...v0.68.2) (2026-06-26)


### Bug Fixes

* adopt modern Common text components ([4f2debc](https://github.com/minekube/gate/commit/4f2debcde3c083df814c078b97a590e22edcd287))

## [0.68.1](https://github.com/minekube/gate/compare/v0.68.0...v0.68.1) (2026-06-26)


### Bug Fixes

* **deps:** update dependency build.buf.gen:minekube_gate_grpc_java to v1.82.1.1.20241118150055.50fffb007499 ([#832](https://github.com/minekube/gate/issues/832)) ([48a2c54](https://github.com/minekube/gate/commit/48a2c5434adee9c8bfef94d12eaf992d57827e62))

## [0.68.0](https://github.com/minekube/gate/compare/v0.67.0...v0.68.0) (2026-06-23)


### Features

* route dynamic servers through managed Via ([d22711d](https://github.com/minekube/gate/commit/d22711dc53bb024bafa08b741f29454d332581c2))

## [0.67.0](https://github.com/minekube/gate/compare/v0.66.40...v0.67.0) (2026-06-23)


### Features

* use vialite auto latest subprocess runtime ([c174b31](https://github.com/minekube/gate/commit/c174b3153769c33873b25a27f2e8695b977f3cb6))

## [0.66.40](https://github.com/minekube/gate/compare/v0.66.39...v0.66.40) (2026-06-23)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.66.39 ([#824](https://github.com/minekube/gate/issues/824)) ([a842a3b](https://github.com/minekube/gate/commit/a842a3b22566e331ff113dc279cd34ca1fc456b1))

## [0.66.39](https://github.com/minekube/gate/compare/v0.66.38...v0.66.39) (2026-06-23)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.66.38 ([#816](https://github.com/minekube/gate/issues/816)) ([318d0ba](https://github.com/minekube/gate/commit/318d0ba66dd7551c29d8a4f295748f74d7aa5830))

## [0.66.38](https://github.com/minekube/gate/compare/v0.66.37...v0.66.38) (2026-06-22)


### Bug Fixes

* **deps:** update geyserlite to v0.3.14 ([a3e7ed7](https://github.com/minekube/gate/commit/a3e7ed723db9b0037690d33854aa602a21255f97))

## [0.66.37](https://github.com/minekube/gate/compare/v0.66.36...v0.66.37) (2026-06-22)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.66.36 ([#806](https://github.com/minekube/gate/issues/806)) ([6549dfe](https://github.com/minekube/gate/commit/6549dfe607102a8906663ae1aab46b220a0e0c2e))

## [0.66.36](https://github.com/minekube/gate/compare/v0.66.35...v0.66.36) (2026-06-22)


### Bug Fixes

* retain queued backend keepalive replies ([#807](https://github.com/minekube/gate/issues/807)) ([03af8de](https://github.com/minekube/gate/commit/03af8dea7ef15c10baeec465354af0162f95b4ab))

## [0.66.35](https://github.com/minekube/gate/compare/v0.66.34...v0.66.35) (2026-06-22)


### Bug Fixes

* **deps:** update module github.com/jellydator/ttlcache/v3 to v3.4.1 ([#804](https://github.com/minekube/gate/issues/804)) ([3e3500e](https://github.com/minekube/gate/commit/3e3500e9a46c113756d0d36881b193530c5c43a7))

## [0.66.34](https://github.com/minekube/gate/compare/v0.66.33...v0.66.34) (2026-06-22)


### Bug Fixes

* **deps:** Update geyserlite ([#802](https://github.com/minekube/gate/issues/802)) ([eebb580](https://github.com/minekube/gate/commit/eebb580bf88c79a3fe65fe6551e9c00a879b8871))

## [0.66.33](https://github.com/minekube/gate/compare/v0.66.32...v0.66.33) (2026-06-22)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.66.32 ([#800](https://github.com/minekube/gate/issues/800)) ([84d56d5](https://github.com/minekube/gate/commit/84d56d52086ad48746988d0bc8bbb868811d301a))

## [0.66.32](https://github.com/minekube/gate/compare/v0.66.31...v0.66.32) (2026-06-22)


### Bug Fixes

* **deps:** Update geyserlite to v0.3.12 ([#798](https://github.com/minekube/gate/issues/798)) ([f87a81e](https://github.com/minekube/gate/commit/f87a81e9972862a09f3d700f9a60f96b7bc74c06))

## [0.66.31](https://github.com/minekube/gate/compare/v0.66.30...v0.66.31) (2026-06-22)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.66.30 ([#796](https://github.com/minekube/gate/issues/796)) ([88f1673](https://github.com/minekube/gate/commit/88f1673086827d37f3d84417aafff5a0aabae71d))

## [0.66.30](https://github.com/minekube/gate/compare/v0.66.29...v0.66.30) (2026-06-21)


### Bug Fixes

* **deps:** Update geyserlite to v0.3.10 ([#791](https://github.com/minekube/gate/issues/791)) ([53bbf8f](https://github.com/minekube/gate/commit/53bbf8fb37d6a5b841cbbe0d8a7acc4303369dc4))

## [0.66.29](https://github.com/minekube/gate/compare/v0.66.28...v0.66.29) (2026-06-18)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.66.28 ([#788](https://github.com/minekube/gate/issues/788)) ([fec6844](https://github.com/minekube/gate/commit/fec6844e34b50e1e82df9e0d59554d2fe14fc9ac))

## [0.66.28](https://github.com/minekube/gate/compare/v0.66.27...v0.66.28) (2026-06-17)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.66.26 ([#782](https://github.com/minekube/gate/issues/782)) ([c7745a3](https://github.com/minekube/gate/commit/c7745a3630026fd87773ab281797dc7eb994cfb3))

## [0.66.27](https://github.com/minekube/gate/compare/v0.66.26...v0.66.27) (2026-06-17)


### Bug Fixes

* add musl linux installer assets ([e22541c](https://github.com/minekube/gate/commit/e22541cbf57fa9841eb5ddaf19a913abe6e92c26))

## [0.66.26](https://github.com/minekube/gate/compare/v0.66.25...v0.66.26) (2026-06-16)


### Bug Fixes

* **deps:** update module go.uber.org/zap to v1.28.0 ([#778](https://github.com/minekube/gate/issues/778)) ([a85fe51](https://github.com/minekube/gate/commit/a85fe518c77da8a4f3677c6e6f895e76bd61458c))

## [0.66.25](https://github.com/minekube/gate/compare/v0.66.24...v0.66.25) (2026-06-16)


### Bug Fixes

* **deps:** update module go.minekube.com/gate to v0.66.24 ([#776](https://github.com/minekube/gate/issues/776)) ([d428e12](https://github.com/minekube/gate/commit/d428e120235b3342e8c41a090a28ad5e5e0f892b))

## [0.66.24](https://github.com/minekube/gate/compare/v0.66.23...v0.66.24) (2026-06-16)


### Bug Fixes

* **deps:** update module github.com/pires/go-proxyproto to v0.12.0 ([#770](https://github.com/minekube/gate/issues/770)) ([695f1e2](https://github.com/minekube/gate/commit/695f1e2ce45e51a6b6ac0c721bd17c9da1d7429a))

## [0.66.23](https://github.com/minekube/gate/compare/v0.66.22...v0.66.23) (2026-06-16)


### Bug Fixes

* **deps:** update module connectrpc.com/connect to v1.20.0 ([#763](https://github.com/minekube/gate/issues/763)) ([c6741c7](https://github.com/minekube/gate/commit/c6741c74fb3a2b9dfe749812cf9fbc0c4a4187f3))

## [0.66.22](https://github.com/minekube/gate/compare/v0.66.21...v0.66.22) (2026-06-15)


### Bug Fixes

* **bedrock:** avoid forwarding mobile ping to backend keepalive ([#771](https://github.com/minekube/gate/issues/771)) ([0b6c3ba](https://github.com/minekube/gate/commit/0b6c3ba369db8b01adf1a092848972122c73713f))

## [0.66.21](https://github.com/minekube/gate/compare/v0.66.20...v0.66.21) (2026-06-15)


### Bug Fixes

* **deps:** update module github.com/go-faker/faker/v4 to v4.8.0 ([#768](https://github.com/minekube/gate/issues/768)) ([694b83f](https://github.com/minekube/gate/commit/694b83f8c2af0d14e0ac7b3f1b15e00c4e9faddf))

## [0.66.20](https://github.com/minekube/gate/compare/v0.66.19...v0.66.20) (2026-06-15)


### Bug Fixes

* **deps:** update module github.com/coder/websocket to v1.8.15 ([#766](https://github.com/minekube/gate/issues/766)) ([f321f8c](https://github.com/minekube/gate/commit/f321f8ca7b7ce7d60f1be40476babf3bdf756c8a))

## [0.66.19](https://github.com/minekube/gate/compare/v0.66.18...v0.66.19) (2026-06-15)


### Bug Fixes

* **deps:** update module buf.build/gen/go/minekube/gate/connectrpc/go to v1.20.0-20250516132630-2a0c7768e191.1 ([#761](https://github.com/minekube/gate/issues/761)) ([0c6591e](https://github.com/minekube/gate/commit/0c6591eae358c647fc0671c8cfd8e043a87d5087))

## [0.66.18](https://github.com/minekube/gate/compare/v0.66.17...v0.66.18) (2026-06-14)


### Bug Fixes

* **deps:** update kotlinx-coroutines monorepo to v1.11.0 ([#759](https://github.com/minekube/gate/issues/759)) ([6690cf1](https://github.com/minekube/gate/commit/6690cf1ba8f6c0654c57ff5afced151c8b8e19c8))

## [0.66.17](https://github.com/minekube/gate/compare/v0.66.16...v0.66.17) (2026-06-14)


### Bug Fixes

* **deps:** update grpc-java monorepo to v1.82.0 ([#755](https://github.com/minekube/gate/issues/755)) ([2feb606](https://github.com/minekube/gate/commit/2feb60623c16ac7fc71046c7255544c66e83815e))

## [0.66.16](https://github.com/minekube/gate/compare/v0.66.15...v0.66.16) (2026-06-14)


### Bug Fixes

* **deps:** Update geyserlite to v0.3.5 ([#749](https://github.com/minekube/gate/issues/749)) ([e620e0b](https://github.com/minekube/gate/commit/e620e0b8af0a58f788ef41c2016e3792d2fd2608))

## [0.66.15](https://github.com/minekube/gate/compare/v0.66.14...v0.66.15) (2026-06-13)


### Bug Fixes

* **deps:** update dependency build.buf.gen:minekube_gate_grpc_java to v1.82.0.1.20241118150055.50fffb007499 ([#752](https://github.com/minekube/gate/issues/752)) ([f79e95b](https://github.com/minekube/gate/commit/f79e95b8d6aa5c871f1950e37eabd93d3af99404))

## [0.66.14](https://github.com/minekube/gate/compare/v0.66.13...v0.66.14) (2026-06-13)


### Bug Fixes

* **deps:** bump geyserlite to v0.3.4 ([b574809](https://github.com/minekube/gate/commit/b574809008c25776703fe63327259a625ec198ed))

## [0.66.13](https://github.com/minekube/gate/compare/v0.66.12...v0.66.13) (2026-06-10)


### Bug Fixes

* **deps:** update grpc-java monorepo to v1.81.0 ([#738](https://github.com/minekube/gate/issues/738)) ([f122ad7](https://github.com/minekube/gate/commit/f122ad75a93f01783e99395005ba48ad658cb4ed))

## [0.66.12](https://github.com/minekube/gate/compare/v0.66.11...v0.66.12) (2026-06-10)


### Bug Fixes

* **deps:** update dependency build.buf.gen:minekube_gate_grpc_java to v1.81.0.1.20241118150055.50fffb007499 ([#736](https://github.com/minekube/gate/issues/736)) ([3f260e5](https://github.com/minekube/gate/commit/3f260e51a557b1e4fdb5369cdf163ca5c46db592))

## [0.66.11](https://github.com/minekube/gate/compare/v0.66.10...v0.66.11) (2026-06-09)


### Bug Fixes

* **deps:** update module github.com/gookit/color to v1.6.1 ([#731](https://github.com/minekube/gate/issues/731)) ([da4e57d](https://github.com/minekube/gate/commit/da4e57d343c19cd804ff567214a5072b8d33006b))

## [0.66.10](https://github.com/minekube/gate/compare/v0.66.9...v0.66.10) (2026-06-09)


### Bug Fixes

* **deps:** update module github.com/gammazero/deque to v1.2.1 ([#729](https://github.com/minekube/gate/issues/729)) ([1520d56](https://github.com/minekube/gate/commit/1520d5612ac390191e91eaa522b02e9b5ab9467b))

## [0.66.9](https://github.com/minekube/gate/compare/v0.66.8...v0.66.9) (2026-06-08)


### Bug Fixes

* **deps:** update dependency build.buf.gen:minekube_gate_protocolbuffers_java to v29.5.0.2.20241118150055.50fffb007499 ([#727](https://github.com/minekube/gate/issues/727)) ([e85b87c](https://github.com/minekube/gate/commit/e85b87c244b12a48550f06db43b813c56fa2d4fb))

## [0.66.8](https://github.com/minekube/gate/compare/v0.66.7...v0.66.8) (2026-06-08)


### Bug Fixes

* **deps:** update geyserlite to v0.3.0 ([#722](https://github.com/minekube/gate/issues/722)) ([69bfeb7](https://github.com/minekube/gate/commit/69bfeb7bd3504231a547df13aebbd2f86ad040fe))

## [0.66.7](https://github.com/minekube/gate/compare/v0.66.6...v0.66.7) (2026-06-08)


### Bug Fixes

* **docker:** support managed geyserlite on arm64 ([#717](https://github.com/minekube/gate/issues/717)) ([beda893](https://github.com/minekube/gate/commit/beda893a11a3d158939201746c5686de13100138))

## [0.66.6](https://github.com/minekube/gate/compare/v0.66.5...v0.66.6) (2026-06-06)


### Bug Fixes

* **bedrock:** trust linked Geyser accounts safely ([c307797](https://github.com/minekube/gate/commit/c307797319aa578a78efaa12ff79aa0cc6d39919))

## [0.66.5](https://github.com/minekube/gate/compare/v0.66.4...v0.66.5) (2026-06-04)


### Bug Fixes

* **docker:** use glibc base images so dynamically linked gate binary execs ([#712](https://github.com/minekube/gate/issues/712)) ([9d503c3](https://github.com/minekube/gate/commit/9d503c348a724711835a1fcd78e8434b77024d23))

## [0.66.4](https://github.com/minekube/gate/compare/v0.66.3...v0.66.4) (2026-06-04)


### Bug Fixes

* **java:** allow nil tab list header footer ([#710](https://github.com/minekube/gate/issues/710)) ([10c0f64](https://github.com/minekube/gate/commit/10c0f64af2efbb56298009db868ab6573eb17d48))

## [0.66.3](https://github.com/minekube/gate/compare/v0.66.2...v0.66.3) (2026-06-04)


### Bug Fixes

* **java:** normalize NBT component style booleans ([486e4a8](https://github.com/minekube/gate/commit/486e4a802e26168d832e0c27e1bbd48070eb54e1))

## [0.66.2](https://github.com/minekube/gate/compare/v0.66.1...v0.66.2) (2026-06-04)


### Bug Fixes

* **bedrock:** forward hostnames in managed java geyser ([a71a7d2](https://github.com/minekube/gate/commit/a71a7d26c00cd86199ad11a89f634f9202149e5c))
* **bedrock:** forward hostnames in managed Java Geyser ([392ce14](https://github.com/minekube/gate/commit/392ce14d8c3b1582b0b7226544276c47a148c252))

## [0.66.1](https://github.com/minekube/gate/compare/v0.66.0...v0.66.1) (2026-06-04)


### Bug Fixes

* **bedrock:** wait for managed geyserlite readiness ([cf0a4ef](https://github.com/minekube/gate/commit/cf0a4efaaee747c45381748f3160fb31a875d785))
* **bedrock:** wait for managed geyserlite readiness ([5dcbdf3](https://github.com/minekube/gate/commit/5dcbdf388f73264f271f2d5f7a07b058d175bf11))

## [0.66.0](https://github.com/minekube/gate/compare/v0.65.0...v0.66.0) (2026-06-04)


### Features

* **bedrock:** default managed mode to geyserlite ([c82a7de](https://github.com/minekube/gate/commit/c82a7de629ecbe94e349e2a41c07921045f5968e))
* **bedrock:** default managed mode to geyserlite ([205bb49](https://github.com/minekube/gate/commit/205bb494b4bb6df7b4b05c520b2f34e7075ab6dd))


### Bug Fixes

* **bedrock:** document engine-specific managed config ([7c21844](https://github.com/minekube/gate/commit/7c218447a96dfb4f5104b382227a01293093b1d2))
* **bedrock:** document engine-specific managed config ([4d6038d](https://github.com/minekube/gate/commit/4d6038d3a3590b651e8f9f662de756edb770f0af))
* **bedrock:** handle geyserlite ci platform gaps ([48c4857](https://github.com/minekube/gate/commit/48c48570adf3a54fe36cce1689b362d99a936d19))
* **bedrock:** use geyserlite windows build fix ([f266386](https://github.com/minekube/gate/commit/f266386837184b433bf3ba9922bbd85f0ff0ac74))
* correct PluginMessageEvent source/target in initial connect handler ([#693](https://github.com/minekube/gate/issues/693)) ([a634425](https://github.com/minekube/gate/commit/a6344253ce4c86d8cb5cd77c8689058c3517b4b4))
* **deps:** automate geyserlite updates ([e934efd](https://github.com/minekube/gate/commit/e934efd644bca4ede35ab849f019f3e4b4f12e96))
* **deps:** automate geyserlite updates ([6b2820b](https://github.com/minekube/gate/commit/6b2820ba99c8b2ece26e9d65c8fbde5931ea376e))
* **java:** set packet state for registry-created packets ([6cd71ba](https://github.com/minekube/gate/commit/6cd71baa76eb21a9dddc93a64dd06e37760d4939))
* **java:** set packet state for registry-created packets ([0a9433b](https://github.com/minekube/gate/commit/0a9433b0b12c08a0bb7e526b15c0bca7aa73ad75))
