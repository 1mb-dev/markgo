#!/bin/bash
# Setup git hooks for MarkGo development
# Run this after cloning the repository: ./.githooks/setup.sh

set -e

echo "🔧 Setting up MarkGo git hooks..."

REPO_ROOT=$(git rev-parse --show-toplevel)
cd "$REPO_ROOT"

if [ ! -x .githooks/pre-commit ]; then
    echo "❌ .githooks/pre-commit not found or not executable"
    exit 1
fi

git config core.hooksPath .githooks
echo "✅ Git configured to use .githooks"

if ! command -v gitleaks >/dev/null 2>&1; then
    echo "⚠️  gitleaks is not installed; the pre-commit hook refuses commits until it is."
    echo "   brew install gitleaks, or https://github.com/gitleaks/gitleaks#installing"
fi

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "✨ Git hooks setup complete!"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "The following checks will run before each commit:"
echo "  🔐 Secret detection (gitleaks)"
echo "  ✨ Code formatting (gofmt)"
echo "  🔬 Go vet analysis"
echo "  🧪 Test execution"
echo ""
echo "To bypass checks (not recommended):"
echo "  git commit --no-verify"
echo ""
