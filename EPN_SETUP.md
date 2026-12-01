## 0. Worker on EPN (from login)

Build binary first (on **login**; repeat after code changes):

```bash
make build
```

Start:

```bash
sbatch scripts/epn-worker.sbatch
```

Status:

```bash
squeue -u $USER
```

Stop (break auto-resubmit chain):

```bash
touch .epn-worker-stop
scancel -n alicetraint-worker
```

Cancel train jobs if needed:

```bash
scancel -n alicetraint-train
```

Logs: `alicetraint-worker-%j.out` / `.err`. To follow paste:

```bash
jid=$(squeue -u $USER -n alicetraint-worker -t R -h -o %i | head -1)
tail -f alicetraint-worker-${jid}.out alicetraint-worker-${jid}.err
```

## 1. Interactive (debug)

```bash
srun -N1 -p dev --gres=gpu:1 --mem=32G --pty bash -i
make run
```

If something fails, do before `make run`:

```bash
set -a; source .env; set +a
export PATH=$HOME/go/bin:$PATH
module load Python/v3.10.19-7
source .venv-rocm/bin/activate
"$ALICETRAINT_ALIENV_BIN" setenv "$ALICETRAINT_XJALIENFS_TAG" -c alien-token-init
"$ALICETRAINT_ALIENV_BIN" setenv "$ALICETRAINT_O2PHYSICS_TAG" -c make subsample
```

## 2. venv ROCm (once on GPU node, or after deleting `.venv-rocm`)

```bash
module load Python/v3.10.19-7
python3 -m venv --without-pip .venv-rocm
source .venv-rocm/bin/activate
curl -sS https://bootstrap.pypa.io/get-pip.py | python3
python3 -m pip install -r pdi/requirements.txt
python3 -m pip install --extra-index-url https://download.pytorch.org/whl/rocm5.7 --force-reinstall \
  torch==2.3.1+rocm5.7 torchvision==0.18.1+rocm5.7 'sentry-sdk>=1.40,<2' 'setuptools<81'
```

## 3. Install Go (once, on EPN or login, if `~/go` is missing)

```bash
cd ~
wget https://go.dev/dl/go1.22.10.linux-amd64.tar.gz
tar -xzf go1.22.10.linux-amd64.tar.gz
mkdir -p "$HOME/gopath"
echo 'export PATH=$HOME/go/bin:$PATH' >> ~/.bashrc
echo 'export GOPATH=$HOME/gopath' >> ~/.bashrc
```

## 4. New O2Physics or xjalienfs tag (once on EPN, when the tag disappears from CVMFS)

```bash
ls /cvmfs/alice.cern.ch/el9-x86_64/Modules/modulefiles/O2Physics | sort | tail
```
```bash
ls /cvmfs/alice.cern.ch/el9-x86_64/Modules/modulefiles/xjalienfs | sort | tail
```

Paste `VO_ALICE@O2Physics::<name>` into `.env` as `ALICETRAINT_O2PHYSICS_TAG`.
Paste `VO_ALICE@xjalienfs::<name>` into `.env` as `ALICETRAINT_XJALIENFS_TAG`.
