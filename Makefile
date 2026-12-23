BUILD_VM := build-velarx
RUN_VM   := run-velarx
BINARIES := velarx velarx-monitor velarx-registry velarx-dir

# where to place the velarx binaries on the current machine
DEST := bin/velarx

# faster build. velarx make release uses a fat lto... too much memory and slow
BUILD_ENV := CARGO_PROFILE_RELEASE_LTO=thin CARGO_PROFILE_RELEASE_CODEGEN_UNITS=16

.PHONY: build-velarx copy-velarx install-velarx

# compile velarx in the build VM
# we enforce the caller to specify the commit hash (version) to build velarx
build-velarx:
	@test -n "$(COMMIT)" || { echo "usage: make build-velarx COMMIT=<commit>"; exit 1; }
	limactl start $(BUILD_VM)
	limactl shell --workdir / $(BUILD_VM) bash -lc 'cd ~/velarx && git fetch && git checkout $(COMMIT) && rustup toolchain install && $(BUILD_ENV) make build-engine'

# build VM -> this machine
copy-velarx:
	limactl start $(BUILD_VM)
	mkdir -p $(DEST)
	limactl copy $(addprefix $(BUILD_VM):velarx/target/release/,$(BINARIES)) $(DEST)/

# this machine -> run VM
install-velarx:
	limactl start $(RUN_VM)
	limactl copy $(addprefix $(DEST)/,$(BINARIES)) $(RUN_VM):/tmp/
	limactl shell --workdir /tmp $(RUN_VM) sudo install -m 0755 $(BINARIES) /usr/bin/