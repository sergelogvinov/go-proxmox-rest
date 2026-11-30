# Changelog

## [0.3.0](https://github.com/sergelogvinov/go-proxmox-rest/compare/v0.2.1...v0.3.0) (2026-11-30)


### ⚠ BREAKING CHANGES

* storage.Client.List now takes a ListFilter instead of a type string; use List(ctx, storage.ListFilter{Type: "dir"}).

### Features

* filter List with ListFilter ([fccc075](https://github.com/sergelogvinov/go-proxmox-rest/commit/fccc075c62a05200721c202834046afc31e02678))


### Bug Fixes

* **fakeapi:** free only a failed copy's own target, end tasks once ([8c9b50e](https://github.com/sergelogvinov/go-proxmox-rest/commit/8c9b50eae7219d008cc6166c47bcf75138e73453))
* **fakeapi:** list a copy's target while the copy runs ([ca6aa7c](https://github.com/sergelogvinov/go-proxmox-rest/commit/ca6aa7c9eca954a05f7165001cb7bd7817bcb783))
* return the guest's own error from agent commands ([f68aa27](https://github.com/sergelogvinov/go-proxmox-rest/commit/f68aa2729f6e0af7d5c7f1c84d0b124812122e4c))

## [0.2.1](https://github.com/sergelogvinov/go-proxmox-rest/compare/v0.2.0...v0.2.1) (2026-10-31)


### Bug Fixes

* **fakeapi:** stage a manual task's apply before listing it ([8da3e5d](https://github.com/sergelogvinov/go-proxmox-rest/commit/8da3e5d518a05d84662cede060bc900f55ed7414))

## [0.2.0](https://github.com/sergelogvinov/go-proxmox-rest/compare/v0.1.1...v0.2.0) (2026-10-28)


### Features

* add HA resources API ([44afd00](https://github.com/sergelogvinov/go-proxmox-rest/commit/44afd00ef372b8630f603fdfe4d1cbdebc1165d3))
* **fakeapi:** model a guest launch and fail one route on purpose ([4606789](https://github.com/sergelogvinov/go-proxmox-rest/commit/4606789a7b7671bd81274071b7a979deb6a2a67d))
* **qemu:** export EncodeConfig ([894de17](https://github.com/sergelogvinov/go-proxmox-rest/commit/894de17e48883278e8d5273dfeecf31f638d0db4))
* return task handles from async operations ([bfec256](https://github.com/sergelogvinov/go-proxmox-rest/commit/bfec2566d1842c99e14f4b3f604fd86ac4649950))


### Bug Fixes

* classify Proxmox errors in one place ([309dc6c](https://github.com/sergelogvinov/go-proxmox-rest/commit/309dc6c6807ebc734a52a899d48d1ce027b43cbf))
* decode indexed config families through params ([e514881](https://github.com/sergelogvinov/go-proxmox-rest/commit/e51488166fe50756421452d2cfab6faba0589e93))
* decode vzdump defaults' property-string fields ([9d0393c](https://github.com/sergelogvinov/go-proxmox-rest/commit/9d0393cf8523f7bd3c30ea3c5c6689139e87e0c8))
* read APIError message from JSON body behind reverse proxy ([b5f9192](https://github.com/sergelogvinov/go-proxmox-rest/commit/b5f919227c10c391da5490c88d98096d52d22719)), closes [#7](https://github.com/sergelogvinov/go-proxmox-rest/issues/7)
* run HA e2e tests against Proxmox VE 9 ([507754e](https://github.com/sergelogvinov/go-proxmox-rest/commit/507754eb5acd3f1fd2f1cb9a079c5c937d397e29))
* treat "not HA managed" as not found ([f2f5c32](https://github.com/sergelogvinov/go-proxmox-rest/commit/f2f5c3293eeaa2bac84866d7adef9479be25ac8a))

## [0.1.1](https://github.com/sergelogvinov/go-proxmox-rest/compare/v0.1.0...v0.1.1) (2026-10-05)


### Bug Fixes

* comment ([a5d009e](https://github.com/sergelogvinov/go-proxmox-rest/commit/a5d009e1053b7ab3d5d8a46de661521ad39683ba))
* gh-actions ([b90116c](https://github.com/sergelogvinov/go-proxmox-rest/commit/b90116c0c4e6905946691dbfe389812150853311))
* retryCount validation ([f15b4d9](https://github.com/sergelogvinov/go-proxmox-rest/commit/f15b4d91fcb5d708cea542335326c9099cb38d18))

## [0.1.0](https://github.com/sergelogvinov/go-proxmox-rest/compare/v0.0.1...v0.1.0) (2026-09-20)


### Features

* add cluster resources management ([6e22478](https://github.com/sergelogvinov/go-proxmox-rest/commit/6e224781ac8d305fd39684d3cd5d3257a48e038e))
* attach and detach block devices ([af07fed](https://github.com/sergelogvinov/go-proxmox-rest/commit/af07feded5ed3e8f1283a1c0106decf4cc18268c))
* basic qemu ([4b8774e](https://github.com/sergelogvinov/go-proxmox-rest/commit/4b8774e0b401e6358bdd4dfb4ea1738a722281ec))
* cluster jobs and backup ([616eade](https://github.com/sergelogvinov/go-proxmox-rest/commit/616eadee3bed53317dfcfdc22e6588d654dad2a0))
* cluster rbac note ([2bb290f](https://github.com/sergelogvinov/go-proxmox-rest/commit/2bb290fbbcaf816ddc768e6ccc31778b09d97b7a))
* creat disk from source ([5b4d5e7](https://github.com/sergelogvinov/go-proxmox-rest/commit/5b4d5e74b48f7457a0b2b347cd687b16b33abc46))
* create vms ([03c25b0](https://github.com/sergelogvinov/go-proxmox-rest/commit/03c25b0079f73825142568aabb9082d1024181fe))
* delete vms ([95dc2e1](https://github.com/sergelogvinov/go-proxmox-rest/commit/95dc2e109d3db04508a1ea78ae98939f2a5d9b93))
* e2e pools ([eec936f](https://github.com/sergelogvinov/go-proxmox-rest/commit/eec936f4d34f4f9bb2ce1915d1c3f970c134474f))
* fake api ([f314bad](https://github.com/sergelogvinov/go-proxmox-rest/commit/f314badde741255f4dc01ef1457ebf2ca4fc078d))
* firewall ([48857ca](https://github.com/sergelogvinov/go-proxmox-rest/commit/48857ca1befc3924f115a62c53c9bda5c105fdf4))
* first commit ([d4aca9c](https://github.com/sergelogvinov/go-proxmox-rest/commit/d4aca9ca5453097493a7ff800b2a690ea884d38e))
* gh release please ([de98923](https://github.com/sergelogvinov/go-proxmox-rest/commit/de98923206c28fb01837fc313c16210c2c26da27))
* ha group and rules ([a96904a](https://github.com/sergelogvinov/go-proxmox-rest/commit/a96904af1878cd3b47b9b099c4cba68eb891f27b))
* ha status ([b1cb86c](https://github.com/sergelogvinov/go-proxmox-rest/commit/b1cb86cf4bd4d852c75f9672891253e3e759c17b))
* logs ([80a2ac2](https://github.com/sergelogvinov/go-proxmox-rest/commit/80a2ac2b310421a768936c7a907a645d98562d67))
* lxc basics ([a752f79](https://github.com/sergelogvinov/go-proxmox-rest/commit/a752f79c5a6dcfda2d9810566485501c0b3d42c0))
* lxc config structs ([67c96f0](https://github.com/sergelogvinov/go-proxmox-rest/commit/67c96f03e9db83c82b99a6ea4ae757957259e34b))
* lxc config structs ([b88deda](https://github.com/sergelogvinov/go-proxmox-rest/commit/b88deda270a305f6d1862570f641fe06d79bbcb4))
* lxc resize migrate ([5739df5](https://github.com/sergelogvinov/go-proxmox-rest/commit/5739df573af49db4537c4bdbf0c4d2d71248307f))
* mapping ([d43f70c](https://github.com/sergelogvinov/go-proxmox-rest/commit/d43f70cc57a2d0965910cf91ef7c89134092c238))
* minimal for pools and storage ([c201ca5](https://github.com/sergelogvinov/go-proxmox-rest/commit/c201ca55dba142725f20f9e7723d692c5b87c692))
* nextid ([4ec1c57](https://github.com/sergelogvinov/go-proxmox-rest/commit/4ec1c57b148d9aa3e8dc837f28673921aff90a2b))
* node storage image copy ([795ff6f](https://github.com/sergelogvinov/go-proxmox-rest/commit/795ff6f05cfd3e7e0ff76e030fc2e6bb3f29fad9))
* nodes basic ([f65f7c6](https://github.com/sergelogvinov/go-proxmox-rest/commit/f65f7c6e0f3ecbe8cbae140113c3dfa55dd15f69))
* nodes ceph ([6cd94de](https://github.com/sergelogvinov/go-proxmox-rest/commit/6cd94decd89edc92bfe4d92b515a68de1497603e))
* nodes hardware ([671ae59](https://github.com/sergelogvinov/go-proxmox-rest/commit/671ae59d36549564fa70b74dd695c739afa18bfa))
* nodes rbac note ([64d7351](https://github.com/sergelogvinov/go-proxmox-rest/commit/64d73514a24fe3d5bcb6882a9d9bc089d5b768ab))
* nodes rbac note ([0cfe814](https://github.com/sergelogvinov/go-proxmox-rest/commit/0cfe81411d112129fefb767a5c1570e42ba8fce7))
* nodes storage ([f1ea0ed](https://github.com/sergelogvinov/go-proxmox-rest/commit/f1ea0ed337acf486c6e0a1c795746f8458a6fc32))
* nodes tasks ([2aee99c](https://github.com/sergelogvinov/go-proxmox-rest/commit/2aee99c9b4e4206d61de12fcee2e6cff319f66b5))
* nodes vzdump ([250e361](https://github.com/sergelogvinov/go-proxmox-rest/commit/250e36163d0051e2d3f92e12c0499466921b245b))
* pool and storage rbac note ([f1790e5](https://github.com/sergelogvinov/go-proxmox-rest/commit/f1790e5c934b194314de1641ef438de87f29a82a))
* qemu custom cpu ([5447d90](https://github.com/sergelogvinov/go-proxmox-rest/commit/5447d90bea677764b82a79f4684e1cdad1af398a))
* qemu template ([d58a99c](https://github.com/sergelogvinov/go-proxmox-rest/commit/d58a99c55d7f18306f0dd4e2e285c95dd842e1e8))
* replication ([77996c5](https://github.com/sergelogvinov/go-proxmox-rest/commit/77996c515fbec4ebcf3f43859c7b018e43f7b7c9))
* storage filter ([79876f5](https://github.com/sergelogvinov/go-proxmox-rest/commit/79876f53c0b3cbba0a459b009f5b3dc56b61645b))
* sync api schema ([ce98a82](https://github.com/sergelogvinov/go-proxmox-rest/commit/ce98a82709028b292df3784e7e2a471d9be2b717))
* task wait ([c7facc7](https://github.com/sergelogvinov/go-proxmox-rest/commit/c7facc756046ff615b1c36adbdcf42cd7233922b))
* upload file to storage ([fba63ec](https://github.com/sergelogvinov/go-proxmox-rest/commit/fba63eced57a7f6621684bd6654fb5df000de914))
* upload images to storage ([58ede52](https://github.com/sergelogvinov/go-proxmox-rest/commit/58ede52d190dd13c79dc6536a086abf99dd52d8d))
* vm config ([442c5fc](https://github.com/sergelogvinov/go-proxmox-rest/commit/442c5fc76fe21879b8d7a40def7f27428c83561c))
* vm config structs ([44470f4](https://github.com/sergelogvinov/go-proxmox-rest/commit/44470f4fdc63d7efcefdf33fad0b39c4ce33ee1b))
* vm config structs ([b8bb2f0](https://github.com/sergelogvinov/go-proxmox-rest/commit/b8bb2f033185f02dc53437e7e42425ce8659704a))
* vm config structs ([8f020e5](https://github.com/sergelogvinov/go-proxmox-rest/commit/8f020e5abd648e492d1a40a573657ee4989d14d5))
* vms agent and disk tools ([cd078c5](https://github.com/sergelogvinov/go-proxmox-rest/commit/cd078c58cd88c495957b9a0f0a23435a88efac13))
* vms cloudinit and firewall ([171c603](https://github.com/sergelogvinov/go-proxmox-rest/commit/171c6039a2d16311c3a487cd2148733a3681b49b))


### Bug Fixes

* baseUrl for loadbalancers ([b71e15a](https://github.com/sergelogvinov/go-proxmox-rest/commit/b71e15a360e62b1d28656011a5e837814ef8deb1))
* decode encode proxmox params ([78c8c06](https://github.com/sergelogvinov/go-proxmox-rest/commit/78c8c06820dc79fe15769bc4899b32a1b8a9a694))
* e2e tests ([3d8f2b4](https://github.com/sergelogvinov/go-proxmox-rest/commit/3d8f2b4e07ad7faab30c75106839289f3c597bf6))
* error not found ([f188e20](https://github.com/sergelogvinov/go-proxmox-rest/commit/f188e202d0daaf9a199c379ea67ebda97408519d))
* go mod path ([546a80b](https://github.com/sergelogvinov/go-proxmox-rest/commit/546a80b18b6cabe23d937066533e90ee300ccd81))
* lxc network ([ac9187e](https://github.com/sergelogvinov/go-proxmox-rest/commit/ac9187eb2f2bf0015df4b2769d4ebba5fe2aeead))
* pool update members ([d162b12](https://github.com/sergelogvinov/go-proxmox-rest/commit/d162b12c073ddbc8f83f53f23a92ae28c68f8b42))
* storage ([b1956ae](https://github.com/sergelogvinov/go-proxmox-rest/commit/b1956aecb5a9172fe0663c555dc696164cfeb030))
* storage ([d32425a](https://github.com/sergelogvinov/go-proxmox-rest/commit/d32425a4956c5f94e2874605a65bc4146966b46f))
* test ([9da448c](https://github.com/sergelogvinov/go-proxmox-rest/commit/9da448c7ab305fd4f7d47b979b57a7a584e87a23))
* vm tags list ([27a5911](https://github.com/sergelogvinov/go-proxmox-rest/commit/27a5911bf6aef5d6870581a2586d255621c60cc5))
