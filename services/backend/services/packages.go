package services

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/texauhq/texau-v3-workflows/services/backend/clients"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
	"github.com/texauhq/texau-v3-workflows/services/backend/pkg/bundlevalidator"
)

func formatBundleDiagnostics(diags []bundlevalidator.Diagnostic) []string {
	if len(diags) == 0 {
		return nil
	}
	out := make([]string, 0, len(diags))
	for _, d := range diags {
		if d.Path != "" {
			out = append(out, fmt.Sprintf("%s: %s", d.Path, d.Message))
		} else {
			out = append(out, d.Message)
		}
	}
	return out
}

// GetAllPackages retrieves all packages with filtering and pagination
func (s *service) GetAllPackages(ctx context.Context, req *requests.GetPackagesRequest) (*responses.GetPackagesResponse, error) {
	// Calculate skip
	skip := (req.Page - 1) * req.Limit

	// Build filters
	filters := make(map[string]interface{})
	if req.Search != "" {
		filters["search"] = req.Search
	}
	if len(req.Categories) > 0 {
		filters["categories"] = req.Categories
	}
	if req.IsActive != nil {
		filters["isActive"] = *req.IsActive
	}
	if req.IsSystemPackage != nil {
		filters["isSystemPackage"] = *req.IsSystemPackage
	}

	// Validate sortBy field
	validSortFields := map[string]bool{
		"displayName": true,
		"createdAt":   true,
	}
	if !validSortFields[req.SortBy] {
		req.SortBy = "createdAt"
	}

	// Validate sortOrder
	req.SortOrder = strings.ToLower(req.SortOrder)
	if req.SortOrder != "asc" && req.SortOrder != "desc" {
		req.SortOrder = "desc"
	}

	// Determine which fields to select based on minimal flag
	var selectFields []string
	if req.Minimal {
		// Only fetch id and displayName for minimal responses
		selectFields = []string{"id", "displayName"}
	}
	// If selectFields is empty, all fields will be fetched (default behavior)

	packages, total, err := s.repo.GetPackages(ctx, filters, req.Limit, skip, req.SortBy, req.SortOrder, selectFields...)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get packages")
		return nil, fmt.Errorf("failed to get packages: %w", err)
	}

	// Convert to response format
	packageResponses := make([]responses.PackageResponse, len(packages))
	for i, pkg := range packages {
		packageResponses[i] = *responses.ToPackageResponse(&pkg)
	}

	// Calculate pagination metadata
	totalPages := 0
	if req.Limit > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(req.Limit)))
	}

	return &responses.GetPackagesResponse{
		Data: packageResponses,
		Pagination: responses.PaginationMeta{
			Total:      total,
			Page:       req.Page,
			Limit:      req.Limit,
			TotalPages: totalPages,
		},
	}, nil
}

// GetPackageByID retrieves a single package by ID
func (s *service) GetPackageByID(ctx context.Context, packageID string) (*responses.PackageResponse, error) {
	pkg, err := s.repo.GetPackageByID(ctx, packageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get package by ID")
		// Check if it's a "not found" error
		if err.Error() == "failed to get package by ID: package not found" || err.Error() == "package not found" {
			return nil, fmt.Errorf("package not found")
		}
		return nil, fmt.Errorf("failed to get package by ID: %w", err)
	}

	return responses.ToPackageResponse(pkg), nil
}

// CreatePackage creates a new package
func (s *service) CreatePackage(ctx context.Context, req *requests.CreatePackageRequest) (*responses.CreatePackageResponse, error) {
	s.logger.Info(ctx, "CreatePackage started", "packageKey", req.PackageKey)

	// Validate package strictly using bundlevalidator
	pkgSpec := &bundlevalidator.PackageSpec{
		PackageKey:      req.PackageKey,
		DisplayName:     req.DisplayName,
		IsTexauProvided: req.IsTexauProvided,
		Categories:      req.Categories,
		AuthConfig:      req.AuthConfig,
		TestConfig:      req.TestConfig,
		IsActive:        &req.IsActive,
		IsSystemPackage: &req.IsSystemPackage,
	}
	if req.Description != nil {
		pkgSpec.Description = *req.Description
	}
	if req.IconURL != nil {
		pkgSpec.IconURL = *req.IconURL
	}
	if valRes := bundlevalidator.ValidatePackage(pkgSpec, bundlevalidator.Options{}); !valRes.Valid {
		return &responses.CreatePackageResponse{
			Success: false,
			Errors:  formatBundleDiagnostics(valRes.Errors),
		}, nil
	}

	// Check for duplicate packageKey
	existingPkg, err := s.repo.GetActionPackageByKey(ctx, req.PackageKey)
	if err == nil && existingPkg != nil {
		return &responses.CreatePackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Package with packageKey '%s' already exists", req.PackageKey)},
		}, nil
	}

	// Convert testConfig and authConfig to JSON
	testConfigJSON, err := json.Marshal(req.TestConfig)
	if err != nil {
		return &responses.CreatePackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to marshal testConfig: %s", err.Error())},
		}, nil
	}

	authConfigJSON, err := json.Marshal(req.AuthConfig)
	if err != nil {
		return &responses.CreatePackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to marshal authConfig: %s", err.Error())},
		}, nil
	}

	// Create package model
	pkg := &models.ActionPackage{
		PackageKey:      req.PackageKey,
		DisplayName:     req.DisplayName,
		Description:     req.Description,
		IsTexauProvided: req.IsTexauProvided,
		IconURL:         req.IconURL,
		Categories:      models.StringArray(req.Categories),
		TestConfig:      json.RawMessage(testConfigJSON),
		AuthConfig:      json.RawMessage(authConfigJSON),
		IsActive:        req.IsActive,
		IsSystemPackage: req.IsSystemPackage,
	}

	// Save to database
	if err := s.repo.CreatePackage(ctx, pkg); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to create package")
		return &responses.CreatePackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to create package: %s", err.Error())},
		}, nil
	}

	s.logger.Info(ctx, "Package created successfully", "packageId", pkg.ID, "packageKey", pkg.PackageKey)

	return &responses.CreatePackageResponse{
		Success: true,
		Data:    responses.ToPackageResponse(pkg),
	}, nil
}

// GeneratePackage generates a package using AI
func (s *service) GeneratePackage(ctx context.Context, req *requests.GeneratePackageRequest) (*responses.GeneratePackageResponse, error) {
	s.logger.Info(ctx, "GeneratePackage started", "providerName", req.ProviderName)

	// Build prompt for package generation
	prompt := BuildGeneratePackagePrompt(req, s.config.BackendURL)

	// Call OpenAI API
	openAIClient := clients.NewOpenAIClient(s.config.OpenAIAPIKey, s.config.OpenAIModelAdmin)
	s.logger.Info(ctx, "Calling OpenAI API for package generation", "model", s.config.OpenAIModelAdmin)
	openAIResponse, err := openAIClient.GenerateContent(ctx, prompt)
	if err != nil {
		s.logger.WithError(ctx, err).Error("OpenAI API call failed for package generation")
		return &responses.GeneratePackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to generate package: %s", err.Error())},
		}, nil
	}

	// Parse JSON response into structured format
	var generatedData responses.GeneratedPackageData
	if err := json.Unmarshal([]byte(openAIResponse), &generatedData); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse OpenAI response as JSON")
		return &responses.GeneratePackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to parse OpenAI response as JSON: %s", err.Error())},
		}, nil
	}

	// Validate required fields
	if generatedData.PackageKey == "" {
		return &responses.GeneratePackageResponse{
			Success: false,
			Errors:  []string{"Generated package missing required field: packageKey"},
		}, nil
	}
	if generatedData.DisplayName == "" {
		return &responses.GeneratePackageResponse{
			Success: false,
			Errors:  []string{"Generated package missing required field: displayName"},
		}, nil
	}
	if generatedData.TestConfig == nil {
		return &responses.GeneratePackageResponse{
			Success: false,
			Errors:  []string{"Generated package missing required field: testConfig"},
		}, nil
	}
	if generatedData.AuthConfig == nil {
		return &responses.GeneratePackageResponse{
			Success: false,
			Errors:  []string{"Generated package missing required field: authConfig"},
		}, nil
	}

	// Return the AI-generated package data without creating the package
	// Admin will review and call create package endpoint separately
	s.logger.Info(ctx, "Package generated successfully (not saved to database)")
	return &responses.GeneratePackageResponse{
		Success: true,
		Data:    &generatedData,
	}, nil
}

// UpdatePackage updates an existing package
func (s *service) UpdatePackage(ctx context.Context, packageID string, req *requests.UpdatePackageRequest) (*responses.UpdatePackageResponse, error) {
	s.logger.Info(ctx, "UpdatePackage started", "packageId", packageID)

	// Verify package exists
	existingPkg, err := s.repo.GetPackageByID(ctx, packageID)
	if err != nil {
		if err.Error() == "package not found" {
			return &responses.UpdatePackageResponse{
				Success: false,
				Errors:  []string{"Package not found"},
			}, nil
		}
		s.logger.WithError(ctx, err).Error("Failed to get package by ID")
		return &responses.UpdatePackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to get package: %s", err.Error())},
		}, nil
	}

	// Validate merged package state using bundlevalidator
	// AllowLegacyKeys is enabled for updates to existing packages, and AllowMissingLegacyTestConfig
	// is enabled when testConfig is not being modified in this request.
	mergedSpec := &bundlevalidator.PackageSpec{
		PackageKey:      existingPkg.PackageKey,
		DisplayName:     existingPkg.DisplayName,
		IsTexauProvided: existingPkg.IsTexauProvided,
		Categories:      []string(existingPkg.Categories),
	}
	if existingPkg.Description != nil {
		mergedSpec.Description = *existingPkg.Description
	}
	if existingPkg.IconURL != nil {
		mergedSpec.IconURL = *existingPkg.IconURL
	}
	if len(existingPkg.AuthConfig) > 0 {
		var existingAuth map[string]interface{}
		if err := json.Unmarshal(existingPkg.AuthConfig, &existingAuth); err == nil {
			mergedSpec.AuthConfig = existingAuth
		}
	}
	if len(existingPkg.TestConfig) > 0 {
		var existingTest map[string]interface{}
		if err := json.Unmarshal(existingPkg.TestConfig, &existingTest); err == nil {
			mergedSpec.TestConfig = existingTest
		}
	}
	previousSpec := *mergedSpec
	if req.DisplayName != nil {
		mergedSpec.DisplayName = *req.DisplayName
	}
	if req.Description != nil {
		mergedSpec.Description = *req.Description
	}
	if req.IconURL != nil {
		mergedSpec.IconURL = *req.IconURL
	}
	if req.Categories != nil {
		mergedSpec.Categories = req.Categories
	}
	if req.AuthConfig != nil {
		mergedSpec.AuthConfig = req.AuthConfig
	}
	if req.TestConfig != nil {
		mergedSpec.TestConfig = req.TestConfig
	}
	valRes := bundlevalidator.ValidatePackage(mergedSpec, bundlevalidator.Options{
		AllowLegacyKeys:              true,
		AllowMissingLegacyTestConfig: req.TestConfig == nil,
	})
	if req.AuthConfig != nil || req.TestConfig != nil {
		valRes.Add(bundlevalidator.ValidatePackageCredentialDestinations(&previousSpec, mergedSpec)...)
	}
	if !valRes.Valid {
		return &responses.UpdatePackageResponse{
			Success: false,
			Errors:  formatBundleDiagnostics(valRes.Errors),
		}, nil
	}

	// Build updates map
	updates := make(map[string]interface{})
	if req.DisplayName != nil {
		updates["displayName"] = *req.DisplayName
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.IsTexauProvided != nil {
		updates["isTexauProvided"] = *req.IsTexauProvided
	}
	if req.IconURL != nil {
		updates["iconUrl"] = *req.IconURL
	}
	if req.Categories != nil {
		updates["categories"] = models.StringArray(req.Categories)
	}
	if req.TestConfig != nil {
		testConfigJSON, err := json.Marshal(req.TestConfig)
		if err != nil {
			return &responses.UpdatePackageResponse{
				Success: false,
				Errors:  []string{fmt.Sprintf("Failed to marshal testConfig: %s", err.Error())},
			}, nil
		}
		updates["testConfig"] = json.RawMessage(testConfigJSON)
	}
	if req.AuthConfig != nil {
		authConfigJSON, err := json.Marshal(req.AuthConfig)
		if err != nil {
			return &responses.UpdatePackageResponse{
				Success: false,
				Errors:  []string{fmt.Sprintf("Failed to marshal authConfig: %s", err.Error())},
			}, nil
		}
		updates["authConfig"] = json.RawMessage(authConfigJSON)
	}
	if req.IsActive != nil {
		updates["isActive"] = *req.IsActive
	}
	if req.IsSystemPackage != nil {
		updates["isSystemPackage"] = *req.IsSystemPackage
	}

	// Update in database
	if err := s.repo.UpdatePackage(ctx, packageID, updates); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to update package")
		return &responses.UpdatePackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to update package: %s", err.Error())},
		}, nil
	}

	// Get updated package
	updatedPkg, err := s.repo.GetPackageByID(ctx, packageID)
	if err != nil {
		s.logger.WithError(ctx, err).Error("Failed to get updated package")
		return &responses.UpdatePackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to get updated package: %s", err.Error())},
		}, nil
	}

	s.logger.Info(ctx, "Package updated successfully", "packageId", packageID)

	return &responses.UpdatePackageResponse{
		Success: true,
		Data:    responses.ToPackageResponse(updatedPkg),
	}, nil
}

// AIEditPackage edits a package using AI instruction
func (s *service) AIEditPackage(ctx context.Context, packageID string, req *requests.AIEditPackageRequest) (*responses.AIEditPackageResponse, error) {
	s.logger.Info(ctx, "AIEditPackage started", "packageId", packageID)

	// Get current package
	currentPkg, err := s.repo.GetPackageByID(ctx, packageID)
	if err != nil {
		if err.Error() == "package not found" {
			return &responses.AIEditPackageResponse{
				Success: false,
				Errors:  []string{"Package not found"},
			}, nil
		}
		s.logger.WithError(ctx, err).Error("Failed to get package by ID")
		return &responses.AIEditPackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to get package: %s", err.Error())},
		}, nil
	}

	// Build edit prompt
	prompt := BuildEditPackagePrompt(currentPkg, req.Instruction)

	// Call OpenAI API
	openAIClient := clients.NewOpenAIClient(s.config.OpenAIAPIKey, s.config.OpenAIModelAdmin)
	s.logger.Info(ctx, "Calling OpenAI API for package edit", "model", s.config.OpenAIModelAdmin)
	openAIResponse, err := openAIClient.GenerateContent(ctx, prompt)
	if err != nil {
		s.logger.WithError(ctx, err).Error("OpenAI API call failed for package edit")
		return &responses.AIEditPackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to edit package: %s", err.Error())},
		}, nil
	}

	// Parse JSON response
	var packageData map[string]interface{}
	if err := json.Unmarshal([]byte(openAIResponse), &packageData); err != nil {
		s.logger.WithError(ctx, err).Error("Failed to parse OpenAI response as JSON")
		return &responses.AIEditPackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to parse OpenAI response as JSON: %s", err.Error())},
		}, nil
	}

	// Convert to UpdatePackageRequest
	updateReq, err := ConvertAIPackageToUpdateRequest(packageData)
	if err != nil {
		return &responses.AIEditPackageResponse{
			Success: false,
			Errors:  []string{fmt.Sprintf("Failed to convert AI response: %s", err.Error())},
		}, nil
	}

	// Update the package
	updateResp, err := s.UpdatePackage(ctx, packageID, updateReq)
	if err != nil {
		return &responses.AIEditPackageResponse{
			Success: false,
			Errors:  []string{err.Error()},
		}, nil
	}

	// Convert UpdatePackageResponse to AIEditPackageResponse
	return &responses.AIEditPackageResponse{
		Success:  updateResp.Success,
		Data:     updateResp.Data,
		Errors:   updateResp.Errors,
		Warnings: updateResp.Warnings,
	}, nil
}
