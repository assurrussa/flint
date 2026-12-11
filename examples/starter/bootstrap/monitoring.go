package bootstrap

import (
	"context"
	"strings"

	"go.laravel.com/config"

	"github.com/assurrussa/flint"
	"github.com/assurrussa/flint/examples/starter/database/seeders"
)

func monitoringModules(
	env *config.Env, panel flint.Config, modules []flint.Module, sources []flint.QueueSnapshotSource,
) (configured []flint.Module, demo bool) {
	monitorWorkflows := panel.IndependentAuth && panel.Access != nil && env.Bool("FLINT_WORKFLOW_MONITOR", true)
	monitorQueues := panel.IndependentAuth && panel.Access != nil && env.Bool("FLINT_QUEUE_MONITOR", true)
	monitorDemo := monitorWorkflows && monitorQueues && monitoringDemoEnabled(env)
	const group = "starter.monitoring"
	if monitorWorkflows || monitorQueues {
		modules = append(modules, flint.Module{
			ID: group, Navigation: []flint.Navigation{{
				ID: group, Group: true, Title: "Monitoring", Titles: map[string]string{"ru": "Мониторинг"},
				Parent: flint.HomeDestination, Order: 84,
			}},
		})
	}
	add := func(m flint.Module) {
		for index, item := range m.Navigation {
			if item.Parent == flint.HomeDestination {
				m.Navigation[index].Parent = group
			}
		}
		modules = append(modules, m)
	}
	var policy *flint.WorkflowMonitorConfig
	if monitorWorkflows {
		scenarios := map[string]flint.WorkflowMonitorScenario{
			"flint.admin-invitation.v1": {
				Title: "Administrator invitation",
				Steps: map[string]string{"queue delivery": "Queue invitation email", "settle invitation 1": "Confirm invitation state"},
				SafeErrors: map[string]string{
					"administrator invitation did not reach a terminal state": "Invitation state could not be confirmed",
				},
			},
		}
		if monitorDemo {
			scenarios[seeders.MonitorScenario] = flint.WorkflowMonitorScenario{
				Title:      "Demo order",
				Steps:      map[string]string{seeders.MonitorStep: "Prepare demo order"},
				SafeErrors: map[string]string{seeders.MonitorError: "Demo warehouse unavailable"},
			}
		}
		policy = &flint.WorkflowMonitorConfig{Scenarios: scenarios, DefaultJournalSummary: true}
		add(flint.WorkflowMonitor(*policy))
	}
	if monitorQueues {
		targets := []flint.QueueMonitorTarget{{Title: "Default queue", DatabaseJobs: true, Workflows: policy}}
		if monitorDemo {
			targets = append(targets, flint.QueueMonitorTarget{
				Title: "Demo jobs", DatabaseJobs: true, Workflows: policy, Connection: databaseDriver, Queue: seeders.MonitorQueue,
			})
		}
		if monitorDemo && len(sources) == 0 {
			sources = monitoringDemoSnapshots()
		}
		if len(sources) != 0 {
			add(flint.QueueMonitorWithSnapshots(sources, targets...))
		} else {
			add(flint.QueueMonitor(targets...))
		}
	}
	return modules, monitorDemo
}

// The disposable monitoring demo uses labeled synthetic data, never an Outbox worker.
func monitoringDemoSnapshots() []flint.QueueSnapshotSource {
	return []flint.QueueSnapshotSource{{
		Backend: "Outbox (demo fixture)", Title: "Demo delivery",
		Read: func(context.Context) (flint.QueueSnapshot, error) {
			ready, active := int64(4), int64(0)
			return flint.QueueSnapshot{Ready: &ready, Active: &active}, nil
		},
	}}
}

func monitoringDemoEnabled(env *config.Env) bool {
	return env.Bool("FLINT_MONITOR_DEMO", false) &&
		env.String("APP_ENV", "") == string(config.Local) &&
		env.String("QUEUE_CONNECTION", "") == databaseDriver &&
		env.String("WORKFLOW_STORE", "") == databaseDriver &&
		strings.HasPrefix(env.String("DATABASE_URL", ""), "sqlite:") &&
		env.String("DB_CONNECTION", "") == "" &&
		env.String("DB_WRITE_URL", "") == "" &&
		len(env.List("DB_READ_HOSTS")) == 0 &&
		env.String("DB_QUEUE_CONNECTION", "") == "" &&
		env.String("DB_WORKFLOW_CONNECTION", "") == ""
}
