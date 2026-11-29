"""Build the pinned community frontend with the fork patch, without editing the submodule."""
import argparse, os, shutil, subprocess, tempfile, zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

def run(*args, cwd=ROOT, env=None):
    subprocess.run(args, cwd=cwd, env=env, check=True)

def pack(build):
    manifest = build / "version.json"
    if not (build / "index.html").is_file() or not manifest.is_file():
        raise SystemExit("Frontend build has no entry point/version manifest")
    dest = ROOT / "application/statics/assets.zip"
    with tempfile.NamedTemporaryFile(dir=dest.parent, suffix=".zip", delete=False) as tmp:
        name = tmp.name
    try:
        with zipfile.ZipFile(name, "w", zipfile.ZIP_DEFLATED, compresslevel=3) as archive:
            for path in sorted(build.rglob("*")):
                if path.is_file(): archive.write(path, "assets/build/" + path.relative_to(build).as_posix())
        os.replace(name, dest)
    finally:
        Path(name).unlink(missing_ok=True)

if __name__ == "__main__":
    parser = argparse.ArgumentParser(); parser.add_argument("version"); parser.add_argument("--work", type=Path); args = parser.parse_args()
    workspace = args.work or (ROOT / "tmp/web-build")
    sha = subprocess.check_output(["git", "rev-parse", "HEAD:assets"], cwd=ROOT, text=True).strip()
    if not workspace.exists():
        workspace.parent.mkdir(parents=True, exist_ok=True)
        run("git", "clone", "--local", "--no-checkout", str(ROOT/"assets"), str(workspace)); run("git", "checkout", "--detach", sha, cwd=workspace)
    if subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=workspace, text=True).strip() != sha: raise SystemExit("Unexpected frontend revision; use a fresh build directory")
    patch = str(ROOT/".build/frontend.patch")
    if subprocess.run(["git", "apply", "--check", patch], cwd=workspace, capture_output=True).returncode == 0: run("git", "apply", patch, cwd=workspace)
    else: run("git", "apply", "--reverse", "--check", patch, cwd=workspace)
    shutil.copytree(ROOT / ".build/overlay", workspace, dirs_exist_ok=True)
    # The repository uses Yarn Classic's lockfile, not npm's resolver.
    corepack = shutil.which("corepack"); yarn = shutil.which("yarn")
    if not (corepack or yarn): raise SystemExit("Install Corepack or Yarn Classic")
    cmd = [corepack, "yarn@1.22.22"] if corepack else [yarn]
    revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    env = dict(os.environ, CLOUDREVEX_FRONTEND_COMMIT=revision, CLOUDREVEX_FRONTEND_VERSION=args.version, NODE_OPTIONS="--max-old-space-size=8192", HUSKY="0")
    run(*cmd,"install","--frozen-lockfile","--non-interactive",cwd=workspace,env=env)
    run(*cmd,"run","build",cwd=workspace,env=env)
    pack(workspace/"build")
