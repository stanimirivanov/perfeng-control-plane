package app

import (
	"log/slog"

	"github.com/stanimirivanov/perfeng-control-plane/internal/httpapi"
	"github.com/stanimirivanov/perfeng-control-plane/internal/integration"
)

// NewApplicationRuntime composes the complete HTTP and reconciliation service
// from acquired resources without starting loops or accessing external systems.
func NewApplicationRuntime(
	config ApplicationConfig,
	resources *StartupResources,
	logger *slog.Logger,
) (*Runtime, error) {
	if config.Validate() != nil || !validRuntimeResources(config, resources) || logger == nil {
		return nil, ErrInvalidConfiguration
	}

	controllers, err := NewKubernetesControllers(resources.Kubernetes)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	reportPlans, err := composeReportInputs(config.Database.CaptureReportInputs, resources.Database, resources.Registry)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	artifactTrust, err := composeRerunArtifactTrust(config.Database.CaptureReportInputs, resources.Database, resources.Registry)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	executionTrust, artifactTrust, err := composeRerunNormalization(config.Database.CaptureReportInputs, resources.Database, resources.Registry, artifactTrust)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	collectors, err := NewArtifactCollectors(
		resources.ArtifactStorage,
		artifactTrust,
		resources.Database, reportPlans,
		config.ArtifactVerification,
	)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	executors, err := NewKubernetesExecutors(
		executionTrust,
		resources.Database, reportPlans,
		controllers,
		collectors,
		resources.ExecutorConfig,
	)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	handler, err := NewAPIHandler(
		resources.Database,
		resources.Authentication,
		resources.Registry,
	)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	handler, err = composeNamedCheckout(handler, resources.namedCheckout, config.HTTPServer.WriteTimeout)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	handler, err = composeNamedCheckoutReads(handler, resources, config.HTTPServer.WriteTimeout, logger)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	handler, err = composeReportContent(handler, resources, config.HTTPServer.WriteTimeout)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	nativeWorkerHandler, err := NewNativeWorkerAPIHandler(
		resources.Database,
		resources.Authentication,
		resources.Registry,
		resources.NativeUploadSigner,
		resources.ArtifactStorage,
		config.NativeWorkerAcquisitionEnabled,
	)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	serviceHandler, err := httpapi.NewServiceHandler(handler, nativeWorkerHandler)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	server, err := NewHTTPServer(serviceHandler, config.HTTPServer)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	reporter, err := NewWorkerEventReporter(logger)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	publisher, err := composeReportingPublisher(config.AnalysisPublicationEnabled, resources.Database, resources.ArtifactStorage, resources.Registry)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	rerunJobs, err := composeRerunJobs(config.Database.CaptureReportInputs, resources.Database, resources.Registry)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}
	reconciliationWorker, err := NewReconciliationWorker(
		ReconciliationDependencies{
			Store:       resources.Database,
			Jobs:        resources.Registry,
			RerunJobs:   rerunJobs,
			Controllers: controllers,
			Collectors:  collectors,
			Executors:   executors,
			Publisher:   publisher,
		},
		reporter.Report,
		config.Worker,
		config.Reconciliation,
	)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}

	var supervised ReconciliationWorker = reconciliationWorker
	if _, _, enabled := resources.Registry.IntegrationNamespaces(); enabled {
		store, ok := resources.Database.(integration.RecoveryStore)
		if !ok {
			return nil, ErrInvalidConfiguration
		}
		supervised = integrationRecovery{next: reconciliationWorker, store: store, report: reporter.Report, every: config.Worker.PollEvery}
	}
	runtime, err := NewRuntime(
		server,
		supervised,
		config.HTTPServer.ShutdownTimeout,
	)
	if err != nil {
		return nil, ErrInvalidConfiguration
	}

	return runtime, nil
}

func validRuntimeResources(config ApplicationConfig, resources *StartupResources) bool {
	return resources != nil && resources.Authentication != nil &&
		(config.NamedCheckoutConfigFile != "") == (resources.namedCheckout != nil) &&
		resources.Database != nil && resources.Registry != nil &&
		resources.ArtifactStorage != nil &&
		resources.NativeUploadSigner != nil &&
		resources.Kubernetes.Namespace == config.Kubernetes.Namespace &&
		resources.Kubernetes.Jobs != nil && resources.Kubernetes.Pods != nil &&
		resources.ExecutorConfig.Validate() == nil
}
