# Made from pmin/templates/program/Makefile, with susynth's own run and demo.
NAME := susynth
# also in .github/workflows/release.yml (files), which has to say the same
FILES := NOTICE LICENSES.md THIRD-PARTY.md licenses/LICENSE-TEXTS.txt
HELPERS := susynth-plughost
TARGETS ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

.PHONY: build test run demo install uninstall dist clean

build:
	CGO_ENABLED=0 go build -trimpath -o $(NAME) ./cmd/$(NAME)
	for h in $(HELPERS); do CGO_ENABLED=0 go build -trimpath -o $$h ./cmd/$$h || exit 1; done

test:
	go vet ./... ./kit/... && CGO_ENABLED=1 go test -race ./... ./kit/...

run: build
	./$(NAME) examples/first.glicol

demo: build
	./$(NAME) render -seconds 16 -o demo.wav examples/first.glicol

# Installs into ~/.local/bin; `make install FLAGS=--system` for /usr/local.
# Afterwards this folder can be deleted.
install: build
	./$(NAME) install $(FLAGS)

uninstall: build
	./$(NAME) uninstall $(FLAGS)

# One archive per target in dist/, with SHA256SUMS.
dist:
	NAME=$(NAME) FILES="$(FILES)" HELPERS="$(HELPERS)" TARGETS="$(TARGETS)" sh scripts/dist.sh

clean:
	rm -rf $(NAME) $(HELPERS) dist
