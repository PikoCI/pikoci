---
description: Pause and unpause PikoCI pipelines and jobs. Temporarily stop build triggering without deleting configuration.
---

# Pause / Unpause

Pipelines and individual jobs can be paused to temporarily stop build triggering without deleting configuration or history.

## Pipeline Pause

Pausing a pipeline **pauses all its jobs**. Each job's paused flag is set individually, so they appear blue in the pipeline graph. Resource checks **continue running** and new versions are recorded, but no builds are created. This prevents a flood of builds when the pipeline is unpaused. Only versions discovered after unpausing trigger builds.

In-flight builds (already started) continue to completion.

## Job Pause

Pausing a job blocks build triggering for that specific job only. Resource checks and other jobs in the pipeline are unaffected. New versions of resources used by the paused job are still tracked.

## Unpause Pipeline

Unpausing a pipeline unpauses the pipeline **and all its jobs**.

## Unpause Job

Unpauses only that specific job. You can unpause individual jobs while the pipeline itself remains paused, which allows selectively re-enabling jobs.

## Visual Indicator

Paused jobs appear blue (`#29ADFF`) in the pipeline graph.

## API

```
POST /teams/{tc}/pipelines/{pc}/pause
POST /teams/{tc}/pipelines/{pc}/unpause
POST /teams/{tc}/pipelines/{pc}/jobs/{jn}/pause
POST /teams/{tc}/pipelines/{pc}/jobs/{jn}/unpause
```

## CLI

```bash
pikoci client -u localhost:8080 pipelines pause -n my-pipeline
pikoci client -u localhost:8080 pipelines unpause -n my-pipeline
pikoci client -u localhost:8080 jobs pause -tc main -pn my-pipeline -n my-job
pikoci client -u localhost:8080 jobs unpause -tc main -pn my-pipeline -n my-job
```

All four need the Write role on the team. See [CLI](CLI.md) for the flags.
