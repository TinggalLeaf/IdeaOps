.PHONY: build frontend backend run test clean

FRONTEND_OUT := ideaops-web/out
EMBED_DIR := server/web/dist
BINARY := bin/ideaops

# 先把前端静态导出产物放进 go:embed 目录，再编译 Go，前端即被打进二进制。
build: frontend backend

frontend:
	cd ideaops-web && pnpm install --frozen-lockfile
	cd ideaops-web && pnpm build:static
	mkdir -p $(EMBED_DIR)
	rm -rf $(EMBED_DIR)/*
	cp -R $(FRONTEND_OUT)/. $(EMBED_DIR)/

backend:
	go build -ldflags="-s -w" -o $(BINARY) ./server

run: build
	./$(BINARY)

test:
	go test ./...

clean:
	rm -rf $(BINARY) $(FRONTEND_OUT) $(EMBED_DIR)/*
