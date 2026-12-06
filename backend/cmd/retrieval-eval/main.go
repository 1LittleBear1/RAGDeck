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
	policy "interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/milvus"
	"interview-agents/internal/pageindexchat"
	"interview-agents/internal/repository"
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
	s24 := flag.Bool("s24", false, "使用 S2.4 演示题库、消融策略及质量门")
	s44 := flag.Bool("s44", false, "使用 S4.4 公开题库与五档消融策略")
	window := flag.Bool("window", true, "对跨段题执行前后各一片扩读")
	flag.Parse()
	if *s24 && *s44 {
		exitIfErr(fmt.Errorf("-s24 与 -s44 不能同时使用"))
	}
	if *s24 || *s44 {
		provided := map[string]bool{}
		flag.Visit(func(f *flag.Flag) { provided[f.Name] = true })
		if *s44 {
			if !provided["dataset"] {
				*datasetPath = "scripts/evaluation/s44_public_corpus/dataset_s44_public_50.json"
			}
			if !provided["profiles"] {
				*profilesPath = "scripts/evaluation/s44_public_corpus/profiles_s44_ablation.json"
			}
		} else {
			if !provided["dataset"] {
				*datasetPath = "scripts/evaluation/s24_demo_corpus/dataset_s24_demo_25.json"
			}
			if !provided["profiles"] {
				*profilesPath = "scripts/evaluation/s24_demo_corpus/profiles_s24_ablation.json"
			}
		}
	}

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
	if *s24 || *s44 {
		thresholds.MinRecallDelta = -0.01
		thresholds.MinRewriteGainDelta = 0
	}
	if *gatesPath != "" {
		thresholds, err = evalio.LoadGateThresholds(*gatesPath)
		exitIfErr(err)
	}

	ctx := context.Background()
	manager, err := milvus.InitMilvusManager(ctx, cfg)
	exitIfErr(err)
	defer func() {
		if err := manager.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()

	targetCollection := cfg.Milvus.CollectionName
	if *collection != "" {
		targetCollection = *collection
	}

	runner := &evaluation.Runner{
		Factory: func(profile evaluation.StrategyProfile) (evaluation.Searcher, error) {
			if *s44 {
				return evalio.NewPublicRetrievalSearcher(cfg, manager, profile, targetCollection)
			}
			return evalio.NewRetrievalSearcher(cfg, manager, profile, targetCollection)
		},
	}
	needSnapshot := evalio.NeedsSnapshot(datasetBundle.Cases)
	if !needSnapshot && cfg.RAG.PageIndex.Enabled && pageindexchat.New(cfg) != nil && needsTreeStore(datasetBundle.Cases, profiles) {
		if err := repository.InitDatabaseOnly(cfg.Database); err != nil {
			fmt.Fprintln(os.Stderr, "树导航数据库不可用，评测将记录降级")
		}
	}
	if needSnapshot {
		exitIfErr(repository.InitDatabaseOnly(cfg.Database))
		snap, err := evalio.LoadActiveSnapshot(ctx, repository.GetDB(), datasetBundle.Cases)
		exitIfErr(err)
		runner.Snapshot = snap
	}
	runner.SkipWindow = !*window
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

func needsTreeStore(cases []evaluation.DatasetCase, profiles []evaluation.StrategyProfile) bool {
	for _, p := range profiles {
		if p.Mode == evaluation.ProfileModeDense {
			continue
		}
		spec, err := policy.ResolveStrategyProfile(p.DomainProfile)
		if err != nil {
			continue
		}
		for _, item := range cases {
			enabled := p.EnableTreeNavigation
			if item.EnableTreeNavigation != nil {
				enabled = item.EnableTreeNavigation
			}
			if item.TenantID != 0 && len(item.KBIDs) > 0 && spec.TreeEnabled(enabled) {
				return true
			}
		}
	}
	return false
}
