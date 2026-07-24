package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"interview-agents/internal/config"
	evaluation "interview-agents/internal/contexts/evaluation/domain"
	evalio "interview-agents/internal/contexts/evaluation/infrastructure"
	"interview-agents/internal/milvus"
)

func main() {
	configPath := flag.String("config", "config.yaml", "Path to backend config file")
	datasetPath := flag.String("dataset", "scripts/evaluation/dataset.json", "Retrieval evaluation dataset JSON path")
	profilesPath := flag.String("profiles", "", "Optional retrieval strategy profile JSON path")
	gatesPath := flag.String("gates", "", "Optional gate threshold JSON path")
	outputPrefix := flag.String("output", "docs/retrieval-regression-report", "Output file prefix without extension")
	baseline := flag.String("baseline", "", "Baseline strategy name override")
	candidate := flag.String("candidate", "", "Candidate strategy name override")
	collection := flag.String("collection", "", "Override collection name")
	flag.Parse()

	cfg, err := config.LoadConfig(*configPath)
	exitIfErr(err)

	datasetBundle, err := evalio.LoadDatasetBundle(*datasetPath)
	exitIfErr(err)

	profiles := evaluation.DefaultProfiles()
	profileVersion := "builtin-defaults"
	if *profilesPath != "" {
		profileBundle, loadErr := evalio.LoadProfileBundle(*profilesPath)
		exitIfErr(loadErr)
		profiles = profileBundle.Profiles
		profileVersion = profileBundle.ProfileVersion
	}
	exitIfErr(evaluation.ValidateStrategyProfiles(profiles))

	thresholds := evaluation.DefaultGateThresholds()
	if *gatesPath != "" {
		thresholds, err = evalio.LoadGateThresholds(*gatesPath)
		exitIfErr(err)
	}

	ctx := context.Background()
	manager, err := milvus.InitMilvusManager(ctx, cfg)
	exitIfErr(err)
	defer manager.Close()

	targetCollection := cfg.Milvus.CollectionName
	if *collection != "" {
		targetCollection = *collection
	}

	runner := &evaluation.Runner{
		Factory: func(profile evaluation.StrategyProfile) (evaluation.Searcher, error) {
			return evalio.NewRetrievalSearcher(cfg, manager, profile, targetCollection)
		},
	}
	report, err := runner.Run(ctx, datasetBundle.Cases, profiles, thresholds, *baseline, *candidate)
	exitIfErr(err)
	report.DatasetVersion = datasetBundle.DatasetVersion
	report.ProfileVersion = profileVersion

	jsonPath := *outputPrefix + ".json"
	mdPath := *outputPrefix + ".md"
	exitIfErr(evalio.SaveReportJSON(jsonPath, report))
	exitIfErr(evalio.SaveReportMarkdown(mdPath, report))
	fmt.Printf("retrieval evaluation report written to %s and %s\n", filepath.Clean(jsonPath), filepath.Clean(mdPath))

	if gateErr := report.Gate.Error(); gateErr != nil {
		fmt.Fprintf(os.Stderr, "retrieval gate failed: %v\n", gateErr)
		os.Exit(2)
	}
}

func exitIfErr(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
