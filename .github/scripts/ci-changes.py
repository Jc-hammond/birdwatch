"""Classify changed files in a pull request to skip unaffected CI jobs.

Fails open: pushes to main, diff errors, shared build/workflow files, and any
unrecognized paths run every job.
"""
import os
import subprocess
import sys

JOBS = ("server_test", "server_bench", "javascript", "swift", "android")

INERT_FILES = {
    "AGENTS.md",
    "CHANGELOG.md",
    "CONTRIBUTING.md",
    "Dockerfile",
    ".dockerignore",
    "LICENSE",
    "LINEAR.md",
    "README.md",
    "SECURITY.md",
    "THIRD_PARTY_NOTICES.txt",
    "compose.yaml",
    ".github/PULL_REQUEST_TEMPLATE.md",
    ".github/size.mjs",
    ".github/size.py",
    ".github/workflows/benchmark.yml",
    ".github/workflows/compose.yml",
    ".github/workflows/fork-size.yml",
}
INERT_PREFIXES = (
    "docs/",
    "website/",
    ".github/ISSUE_TEMPLATE/",
    ".github/PULL_REQUEST_TEMPLATE/",
)
ALL_FILES = {
    ".github/workflows/ci.yml",
    "Makefile",
    "package.json",
    "package-lock.json",
    ".npmrc",
}
ALL_PREFIXES = (".github/scripts/",)
SERVER_BENCH_FILES = {"go.mod", "go.sum"}
SERVER_BENCH_PREFIXES = (
    "cmd/",
    "internal/config/",
    "internal/server/",
    "internal/storage/",
    "bench/",
)
SERVER_TEST_ONLY_FILES = {"server.py", ".gitignore"}
SERVER_TEST_ONLY_PREFIXES = (
    "internal/dashboard/",
    "contract/",
    "birdwatch/",
    "tests/",
)
JS_AND_SERVER_FILES = {"sdks/build.mjs", "sdks/artifacts.mjs"}
JS_AND_SERVER_PREFIXES = (
    "ui/",
    "sdk/",
    "sdks/exact/",
    "sdks/react-native/",
    "sdks/test/",
)
CONFORMANCE_JS = {
    "sdks/conformance/web.test.mjs",
    "sdks/conformance/native.test.mjs",
    "sdks/conformance/exact.test.mjs",
}
CONFORMANCE_SWIFT = {
    "sdks/conformance/swift.test.mjs",
    "sdks/conformance/SwiftDriver.swift",
}


def all_jobs():
    return {job: True for job in JOBS}


def classify(paths):
    if not paths:
        return all_jobs()
    selected = {job: False for job in JOBS}
    for path in paths:
        if path in INERT_FILES or path.startswith(INERT_PREFIXES):
            continue
        if path in ALL_FILES or path.startswith(ALL_PREFIXES):
            return all_jobs()
        if path in SERVER_BENCH_FILES or path.startswith(SERVER_BENCH_PREFIXES):
            selected["server_test"] = True
            selected["server_bench"] = True
        elif path in SERVER_TEST_ONLY_FILES or path.startswith(SERVER_TEST_ONLY_PREFIXES):
            selected["server_test"] = True
        elif path in JS_AND_SERVER_FILES or path.startswith(JS_AND_SERVER_PREFIXES):
            selected["javascript"] = True
            selected["server_test"] = True
        elif path.startswith("sdks/swift/"):
            selected["swift"] = True
            selected["server_test"] = True
        elif path.startswith("sdks/android/"):
            selected["android"] = True
            selected["server_test"] = True
        elif path.startswith("sdks/conformance/"):
            if path in CONFORMANCE_JS:
                selected["javascript"] = True
            elif path in CONFORMANCE_SWIFT:
                selected["swift"] = True
            elif path.startswith("sdks/conformance/android/"):
                selected["android"] = True
            else:
                selected["javascript"] = True
                selected["swift"] = True
                selected["android"] = True
        else:
            # Fail open on any unrecognized path.
            return all_jobs()
    return selected


def changed_files():
    # On pull_request events, actions/checkout@v6 with fetch-depth: 2 checks out
    # GitHub's synthetic merge commit whose first parent is the base branch.
    proc = subprocess.run(
        ["git", "diff", "--name-only", "-z", "--no-renames", "HEAD^1", "HEAD"],
        capture_output=True,
    )
    if proc.returncode != 0:
        return None
    return [entry.decode("utf-8", "surrogateescape") for entry in proc.stdout.split(b"\0") if entry]


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "--files":
        result = classify(sys.argv[2:])
    elif os.environ.get("GITHUB_EVENT_NAME") != "pull_request":
        result = all_jobs()
    else:
        files = changed_files()
        result = all_jobs() if files is None else classify(files)

    lines = [f"{job}={'true' if enabled else 'false'}" for job, enabled in result.items()]
    for line in lines:
        print(line)
    output_path = os.environ.get("GITHUB_OUTPUT")
    if output_path:
        with open(output_path, "a", encoding="utf-8") as fh:
            for line in lines:
                fh.write(line + "\n")


if __name__ == "__main__":
    main()
