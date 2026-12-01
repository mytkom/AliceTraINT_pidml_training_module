#!/bin/bash
#SBATCH -J alicetraint-train
#SBATCH -p dev
#SBATCH -N 1
#SBATCH --gres=gpu:1
#SBATCH --mem=32G
#SBATCH --time=1-00:00:00
#SBATCH --signal=B:TERM@300
#SBATCH -o alicetraint-train-%j.out
#SBATCH -e alicetraint-train-%j.err

set -euo pipefail
cd "${SLURM_SUBMIT_DIR:-$HOME/AliceTraINT_pidml_training_module}"

shopt -s nullglob
for f in alicetraint-train-*.out alicetraint-train-*.err; do
  [[ "$f" == *"-${SLURM_JOB_ID}."* ]] || rm -f "$f"
done

set -a; source .env; set +a

BIN=./bin/AliceTraINT_pidml_training_module
[[ -x "$BIN" ]] || { echo "error: missing $BIN (run make build)" >&2; exit 1; }
[[ -n "${ALICETRAINT_TASK_ID:-}" ]] || { echo "error: ALICETRAINT_TASK_ID not set" >&2; exit 1; }

source /etc/profile.d/modules.sh
source /etc/profile.d/epn-modulepath.sh
module load "${ALICETRAINT_PYTHON_MODULE:-Python/v3.10.19-7}"
source .venv-rocm/bin/activate

"${ALICETRAINT_ALIENV_BIN}" setenv "${ALICETRAINT_XJALIENFS_TAG}" -c alien-token-init
"${ALICETRAINT_ALIENV_BIN}" setenv "${ALICETRAINT_O2PHYSICS_TAG}" -c make subsample

"$BIN"
