package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/igorpooh1978/syrveCloudApi"
	"github.com/oapi-codegen/nullable"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := run(ctx); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	conn, err := syrvecloud.Connect(ctx, syrvecloud.Config{
		AppID:        os.Getenv("SYRVE_APP_ID"),
		ClientSecret: os.Getenv("SYRVE_CLIENT_SECRET"),
		APIKey:       os.Getenv("SYRVE_API_KEY"),
		BaseURL:      os.Getenv("SYRVE_BASE_URL"),
	})
	if err != nil {
		return err
	}
	list, err := conn.GetOrganizations(ctx, nil, nil)
	if err != nil {
		return err
	}
	if len(list.Organizations) == 0 {
		fmt.Println("No organizations are accessible with this API key.")
		return nil
	}
	orgID := list.Organizations[0].Id
	settings, err := conn.GetOrganizationsSettings(ctx, &syrvecloud.OrganizationsSettingsRequest{
		OrganizationIds: nullable.NewNullableWithValue([]syrvecloud.UUID{orgID}),
	}, nil)
	if err != nil {
		return err
	}
	fmt.Printf("Organizations: %d. Settings for %s: %d. Correlation ID: %s\n",
		len(list.Organizations), orgID, len(settings.Organizations), settings.CorrelationId)
	return nil
}
