# Makefile

.PHONY: help docker layers build shell clean distclean install-cli os

.DEFAULT_GOAL := help

help:
	@echo "Targets:"
	@echo "  make docker               - build Docker image"
	@echo "  make layers               - clone/update Yocto layers"
	@echo "  make build DEVICE=<...>   - build wendyos-image (pi0w2|pi5|orin-nano)"
	@echo "  make shell                - interactive shell in build container"
	@echo "  make install-cli          - install wendyos CLI tool (requires uv)"
	@echo "  make os-install           - run interactive OS installer (auto-installs CLI)"
	@echo "  make clean                - remove tmp build dirs (keeps downloads/sstate)"
	@echo "  make distclean            - remove all caches"

docker:
	./scripts/bootstrap.sh

layers:
	./scripts/fetch-layers.sh

build:
	DEVICE=$(DEVICE) ./scripts/build.sh

shell:
	./scripts/enter.sh

install-cli:
	cd cli && bash setup.sh

os-install:
	@if [ ! -f cli/.venv/bin/wendyos ]; then \
		echo "CLI not installed, running install-cli..."; \
		$(MAKE) install-cli; \
	fi
	@cli/.venv/bin/wendyos os install

clean:
	rm -rf yocto/build/*/tmp

distclean:
	rm -rf yocto/build yocto/downloads yocto/sstate-cache out
