#!/usr/bin/env bash
set -e

# Function to print usage
usage() {
    echo "Usage: $0 [--platform <platform>] [--bintype <bintype>] [--arch <arch>] [--skip-frontend] [--current]"
    echo "Platforms: windows, linux, darwin, all"
    echo "Binary Types: full, agent, agent-lite, all"
    echo "Architectures: amd64, arm64, arm, riscv64, mips, mipsle, mips64, mips64le, all"
    echo "Example: $0 --platform linux --bintype full --arch amd64"
    exit 1
}

# Default values
PLATFORM="all"
BINTYPE="all"
ARCH="all"

# build variables
BUILD_DATE="$(date -u +'%Y-%m-%dT%H:%M:%SZ')"
GIT_COMMIT="${BUILD_GIT_COMMIT:-$(git rev-parse HEAD 2>/dev/null || echo unknown)}"
VERSION="${BUILD_VERSION:-$(git describe --tags --abbrev=0 2>/dev/null || echo dev)}"
GIT_BRANCH="${BUILD_GIT_BRANCH:-$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo unknown)}"

if [[ -n "$GITHUB_REF_NAME" ]]; then
    VERSION="$GITHUB_REF_NAME"
fi

# Parse arguments
while [[ "$#" -gt 0 ]]; do
    case $1 in
        --platform) PLATFORM="$2"; shift ;;
        --bintype) BINTYPE="$2"; shift ;;
        --arch) ARCH="$2"; shift ;;
        --skip-frontend) SKIP_FRONTEND=true ;;
        --current) CURRENT=true ;;
        *) usage ;;
    esac
    shift
done

if [[ "$CURRENT" == "true" ]]; then
    PLATFORM=$(uname -s | tr '[:upper:]' '[:lower:]')
    ARCH=$(uname -m)
    if [[ "$ARCH" == "x86_64" ]]; then
        ARCH="amd64"
    fi
    if [[ "$ARCH" == "aarch64" ]]; then
        ARCH="arm64"
    fi
    BINTYPE="full"
fi

case "$PLATFORM" in
    all) PLATFORMS=("windows" "linux" "darwin") ;;
    android) usage ;;
    *) PLATFORMS=("$PLATFORM") ;;
esac

echo "Building for platform: $PLATFORM, binary type: $BINTYPE, architecture: $ARCH"
echo "Build Date: $BUILD_DATE"
echo "Git Commit: $GIT_COMMIT"
echo "Version: $VERSION"

BUILD_LD_FLAGS="-s -w -X 'github.com/VaalaCat/frp-panel/conf.buildDate=${BUILD_DATE}' -X 'github.com/VaalaCat/frp-panel/conf.gitCommit=${GIT_COMMIT}' -X 'github.com/VaalaCat/frp-panel/conf.gitVersion=${VERSION}' -X 'github.com/VaalaCat/frp-panel/conf.gitBranch=${GIT_BRANCH}' -X 'github.com/VaalaCat/frp-panel/conf.ReleaseTag=${RELEASE_TAG:-latest}'"

if [[ "$SKIP_FRONTEND" == "true" ]]; then
    echo "Skipping frontend build"
else
    echo "Building frontend"
    # Prepare build environment
    mkdir -p dist

    # Build frontend
    cd www && pnpm install --frozen-lockfile && pnpm build && cd ..
fi

# Compress router agent-lite binaries with UPX on supported architectures
compress_upx() {
    local file=$1
    local arch=$2
    case "$arch" in
        amd64|arm64|arm|mips|mipsle) ;;
        *)
            echo "Skipping UPX for ${file} (unsupported arch: ${arch})"
            return 0
            ;;
    esac
    if ! command -v upx >/dev/null 2>&1; then
        echo "Warning: upx not found; leaving ${file} uncompressed"
        return 0
    fi
    echo "Compressing ${file} with UPX (before: $(ls -lh "$file" | awk '{print $5}'))"
    if upx --best --lzma "$file"; then
        echo "Compressed ${file} with UPX LZMA (after: $(ls -lh "$file" | awk '{print $5}'))"
    else
        echo "Warning: upx --best --lzma failed for ${file}; retrying with upx --best"
        if upx --best "$file"; then
            echo "Compressed ${file} with UPX (after: $(ls -lh "$file" | awk '{print $5}'))"
        else
            echo "Warning: UPX compression failed for ${file}; keeping uncompressed binary"
            return 0
        fi
    fi
}

# Build function
build_binary() {
    local platform=$1
    local arch=$2
    local bintype=$3
    local output_name=""
    local source_path=""
    local build_tags=""

    # Determine output name, source path, and build tags
    if [[ "$bintype" == "full" ]]; then
        source_path="./cmd/frpp"
        output_name="frp-panel"
    elif [[ "$bintype" == "agent" || "$bintype" == "client" ]]; then
        source_path="./cmd/frppc"
        output_name="frp-panel-agent"
        build_tags="frpp_agent"
    elif [[ "$bintype" == "agent-lite" ]]; then
        source_path="./cmd/frppc"
        output_name="frp-panel-agent-lite"
        build_tags="frpp_agent agent_lite"
    else
        echo "Invalid binary type"
        return 1
    fi

    local tag_args=()
    if [[ -n "$build_tags" ]]; then
        tag_args=(-tags "$build_tags")
    fi

    # Set executable extension for Windows
    local exe_ext=""
    if [[ "$platform" == "windows" ]]; then
        exe_ext=".exe"
    fi

    # Special handling for ARM architectures
    local goarch="$arch"
    if [[ "$arch" == "arm" ]]; then
        goarch="arm"
        if [[ "$platform" == "linux" ]]; then
            # Build for ARMv7 and ARMv6
            for arm_version in 7 6; do
                local arm_output="${output_name}-${platform}-armv${arm_version}l${exe_ext}"
                CGO_ENABLED=0 GOOS="$platform" GOARCH="$goarch" GOARM="$arm_version" \
                go build -trimpath "${tag_args[@]}" -o "dist/${arm_output}" -ldflags "$BUILD_LD_FLAGS" "$source_path"
                if [[ "$bintype" == "agent-lite" ]]; then
                    compress_upx "dist/${arm_output}" "$arch"
                fi
            done
            return 0
        fi
    fi

    # Special handling for MIPS32 architectures (softfloat for router CPUs)
    local gomips=""
    if [[ "$arch" == "mips" || "$arch" == "mipsle" ]]; then
        gomips="softfloat"
    fi

    # Standard build
    local output="${output_name}-${platform}-${arch}${exe_ext}"
    if [[ -n "$gomips" ]]; then
        CGO_ENABLED=0 GOOS="$platform" GOARCH="$goarch" GOMIPS="$gomips" \
        go build -trimpath "${tag_args[@]}" -o "dist/${output}" -ldflags "$BUILD_LD_FLAGS" "$source_path"
    else
        CGO_ENABLED=0 GOOS="$platform" GOARCH="$goarch" \
        go build -trimpath "${tag_args[@]}" -o "dist/${output}" -ldflags "$BUILD_LD_FLAGS" "$source_path"
    fi
    if [[ "$bintype" == "agent-lite" && "$platform" == "linux" ]]; then
        compress_upx "dist/${output}" "$arch"
    fi
}

# Architectures array
ARCHS=()
if [[ "$ARCH" == "all" ]]; then
    ARCHS=("amd64" "arm64" "arm" "riscv64" "mips" "mipsle" "mips64" "mips64le")
else
    ARCHS=("$ARCH")
fi

# Binary types array
BINTYPES=()
if [[ "$BINTYPE" == "all" ]]; then
    BINTYPES=("full" "agent" "agent-lite")
else
    BINTYPES=("$BINTYPE")
fi

# Build matrix
for platform in "${PLATFORMS[@]}"; do
    for arch in "${ARCHS[@]}"; do
        for bintype in "${BINTYPES[@]}"; do
            # 设置darwin和windows的白名单arch，只能是 arm64 amd64
            if [[ "$platform" == "darwin" && "$arch" != "arm64" && "$arch" != "amd64" ]]; then continue; fi
            if [[ "$platform" == "windows" && "$arch" != "arm64" && "$arch" != "amd64" ]]; then continue; fi
            # agent-lite is Linux-only (router/embedded)
            if [[ "$bintype" == "agent-lite" && "$platform" != "linux" ]]; then continue; fi
            # MIPS builds only support linux slim agent / agent-lite (modernc.org/libc sqlite in full binary excludes mips)
            if [[ "$arch" == "mips" || "$arch" == "mipsle" || "$arch" == "mips64" || "$arch" == "mips64le" ]]; then
                if [[ "$platform" != "linux" || "$bintype" == "full" ]]; then continue; fi
            fi
            echo "Building $bintype binary for $platform-$arch"
            build_binary "$platform" "$arch" "$bintype"
        done
    done
done

# Copy cross-platform Agent installer scripts into dist/ for GitHub Releases
mkdir -p dist
cp scripts/agent-install.sh dist/frp-panel-agent-install.sh
cp scripts/agent-install.ps1 dist/frp-panel-agent-install.ps1
cp scripts/agent-install.bat dist/frp-panel-agent-install.bat
chmod +x dist/frp-panel-agent-install.sh

# Move to current directory if current enabled
if [[ "$CURRENT" == "true" ]]; then
    cp "dist/frp-panel-${PLATFORM}-${ARCH}" ./frp-panel
fi

echo "Build Done!"
