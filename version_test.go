package main

import (
	"os/exec"
	"testing"

	lib "github.com/monobilisim/monokit_lib"
	vlib "github.com/monobilisim/monokit_osHealth/vlib"
)

func TestCheckApplicationVersion(t *testing.T) {
	lib.InitConfig(configFiles...)
	lib.InitializeDatabase()

	CheckApplicationVersion(lib.Logger)

	expectedApps := []string{"Docker", "Caddy", "Asterisk", "FrankenPHP", "HAProxy",
		"Jenkins", "MongoDB", "MySQL", "MariaDB", "Nginx",
		"OPNsense", "Postal", "PostgreSQL", "Redis", "Valkey",
		"Vault", "RabbitMQ", "Prometheus", "Zabbix", "PVE",
		"PMG", "PBS", "Zimbra"}

	for _, app := range expectedApps {
		var appVersion lib.Version
		err := lib.DB.Model(&lib.Version{}).Where("name = ?", app).First(&appVersion).Error
		if err != nil {
			t.Errorf("Version record for %s was not created: %v", app, err)
			continue
		}

		if appVersion.Status != "installed" && appVersion.Status != "not-installed" {
			t.Errorf("Expected status 'installed' or 'not-installed' for %s, got '%s'", app, appVersion.Status)
		}
	}
}

func TestVersionChangeCreatesNews(t *testing.T) {
	lib.InitConfig(configFiles...)
	lib.InitializeDatabase()

	if _, err := exec.LookPath("nginx"); err != nil {
		t.Skip("Skipping version change test: nginx is not installed")
	}

	vlib.NginxCheck(lib.Logger)

	var nginxVersion lib.Version
	err := lib.DB.Model(&lib.Version{}).Where("name = ?", "Nginx").First(&nginxVersion).Error
	if err != nil {
		t.Fatalf("Failed to get Nginx version from database: %v", err)
	}

	if nginxVersion.Status != "installed" || nginxVersion.Version == "" {
		t.Fatalf("Expected Nginx to be recorded as installed with a version, got status '%s' version '%s'", nginxVersion.Status, nginxVersion.Version)
	}

	t.Logf("Nginx version recorded as %s", nginxVersion.Version)

	// pretend an older version was recorded before so the check detects an update
	err = lib.DB.Model(&lib.Version{}).Where("name = ?", "Nginx").Update("version", "0.0.1").Error
	if err != nil {
		t.Fatalf("Failed to update Nginx version in database: %v", err)
	}

	vlib.NginxCheck(lib.Logger)

	var news lib.News
	err = lib.DB.Model(&lib.News{}).Order("table_id DESC").First(&news).Error
	if err != nil {
		t.Fatalf("Expected a news record after version change, got error: %v", err)
	}

	if news.Title == "" {
		t.Error("Expected news title to be set after version change")
	}

	t.Logf("News created after version change: %s", news.Title)
}
