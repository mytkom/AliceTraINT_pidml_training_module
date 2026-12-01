package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mytkom/AliceTraINT_pidml_training_module/internal/client"
	"github.com/mytkom/AliceTraINT_pidml_training_module/internal/config"
	"github.com/mytkom/AliceTraINT_pidml_training_module/internal/scripts"
)

func runCommands(commands []scripts.Command, ttId uint) error {
	for _, command := range commands {
		err := command.Run()
		if err != nil {
			if upErr := command.UploadLogs(ttId); upErr != nil {
				log.Printf("Error uploading logs: %v", upErr)
			}
			return err
		}
		if err := command.UploadLogs(ttId); err != nil {
			return err
		}
		if err := command.UploadResults(ttId); err != nil {
			return err
		}
	}

	return nil
}

func handleError(cfg *config.Config, err error, ttId uint) {
	log.Printf("Training Task of id %d, error occured, setting status to failed. Error text: %s", ttId, err.Error())
	err = client.UpdateTaskStatus(cfg, ttId, client.Failed)
	if err != nil {
		log.Printf(err.Error())
	}
}

func removeContents(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	names, err := d.Readdirnames(-1)
	if err != nil {
		return err
	}
	for _, name := range names {
		err = os.RemoveAll(filepath.Join(dir, name))
		if err != nil {
			return err
		}
	}
	return nil
}

func main() {
	cfg := config.LoadConfig()
	trainingConfigPath := filepath.Join(cfg.DataDirPath, "train.json")
	waitDuration := time.Duration(cfg.PoolingWaitSeconds) * time.Second
	taskIDEnv := os.Getenv("ALICETRAINT_TASK_ID")

	err := os.MkdirAll(cfg.DataDirPath, os.ModePerm)
	if err != nil {
		log.Fatal(err.Error())
	}
	err = os.MkdirAll(cfg.ResultsDirPath, os.ModePerm)
	if err != nil {
		log.Fatal(err.Error())
	}
	err = os.MkdirAll(cfg.DatasetCacheDirPath, os.ModePerm)
	if err != nil {
		log.Fatal(err.Error())
	}

	if taskIDEnv == "" {
		for {
			if _, err := os.Stat(".epn-worker-stop"); err == nil {
				log.Printf("exiting: stop file present (.epn-worker-stop)")
				return
			}
			if qout, qerr := exec.Command("squeue", "-n", "alicetraint-train", "-h", "-o", "%i").CombinedOutput(); qerr != nil || len(strings.TrimSpace(string(qout))) > 0 {
				time.Sleep(waitDuration)
				continue
			}

			tt, err := client.GetQueuedTask(cfg)
			if err != nil {
				log.Printf(err.Error())
				time.Sleep(waitDuration)
				continue
			}
			if tt == nil {
				time.Sleep(waitDuration)
				continue
			}

			taskPath := filepath.Join("tasks", strconv.FormatUint(uint64(tt.ID), 10), "task.json")
			if err := os.MkdirAll(filepath.Dir(taskPath), os.ModePerm); err != nil {
				handleError(cfg, err, tt.ID)
				continue
			}
			data, err := json.Marshal(tt)
			if err != nil {
				handleError(cfg, err, tt.ID)
				continue
			}
			if err := os.WriteFile(taskPath, data, os.ModePerm); err != nil {
				handleError(cfg, err, tt.ID)
				continue
			}

			export := fmt.Sprintf("ALL,ALICETRAINT_TASK_ID=%d", tt.ID)
			out, err := exec.Command("sbatch", "--export="+export, "scripts/epn-train.sbatch").CombinedOutput()
			if err != nil {
				handleError(cfg, fmt.Errorf("sbatch: %v: %s", err, strings.TrimSpace(string(out))), tt.ID)
				continue
			}
			fields := strings.Fields(string(out))
			if len(fields) == 0 {
				handleError(cfg, fmt.Errorf("sbatch: empty output"), tt.ID)
				continue
			}
			jobID := fields[len(fields)-1]
			log.Printf("submitted train job %s for task %d", jobID, tt.ID)
		}
		return
	}

	id64, err := strconv.ParseUint(taskIDEnv, 10, 64)
	if err != nil {
		log.Fatal(fmt.Errorf("error: bad ALICETRAINT_TASK_ID: %w", err))
	}
	ttID := uint(id64)

	data, err := os.ReadFile(filepath.Join("tasks", taskIDEnv, "task.json"))
	if err != nil {
		handleError(cfg, err, ttID)
		return
	}
	var tt client.TrainingTaskResponse
	if err := json.Unmarshal(data, &tt); err != nil {
		handleError(cfg, err, ttID)
		return
	}

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM)
	go func() {
		<-sigs
		handleError(cfg, fmt.Errorf("received SIGTERM (walltime reached)"), tt.ID)
		os.Exit(0)
	}()

	err = removeContents(cfg.DataDirPath)
	if err != nil {
		handleError(cfg, err, tt.ID)
		return
	}

	err = removeContents(cfg.ResultsDirPath)
	if err != nil {
		handleError(cfg, err, tt.ID)
		return
	}

	if err := os.RemoveAll("training_runs"); err != nil {
		log.Printf("failed to remove training_runs: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(cfg.PdiDirPath, "training_runs")); err != nil {
		log.Printf("failed to remove %s: %v", filepath.Join(cfg.PdiDirPath, "training_runs"), err)
	}

	jsonString, err := json.Marshal(tt.Configuration)
	if err != nil {
		handleError(cfg, err, tt.ID)
		return
	}
	os.WriteFile(trainingConfigPath, jsonString, os.ModePerm)

	training_commands := []scripts.Command{
		scripts.NewDatasetRunner(
			cfg,
			tt.AODFiles,
			tt.IsONe,
			tt.IsData,
			tt.SubsampleEventCount,
			trainingConfigPath,
		),
		scripts.NewPdiRunner(scripts.PdiCommandTrain, cfg, trainingConfigPath),
	}
	err = runCommands(training_commands, tt.ID)
	if err != nil {
		handleError(cfg, err, tt.ID)
		return
	}

	err = client.UpdateTaskStatus(cfg, tt.ID, client.Benchmarking)
	if err != nil {
		handleError(cfg, err, tt.ID)
		return
	}

	plots_commands := []scripts.Command{
		scripts.NewPdiRunner(scripts.PdiCommandPlots, cfg),
	}
	err = runCommands(plots_commands, tt.ID)
	if err != nil {
		handleError(cfg, err, tt.ID)
		return
	}

	err = client.UpdateTaskStatus(cfg, tt.ID, client.Completed)
	if err != nil {
		handleError(cfg, err, tt.ID)
		return
	}

	log.Printf("exiting: finished task %d", tt.ID)
}
