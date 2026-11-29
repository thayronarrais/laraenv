package sitedoctor

import "testing"

func TestWordPressDebugLogSettings(t *testing.T) {
	for _, tc := range []struct{ config, path, problem string }{
		{"<?php define('WP_DEBUG', true); define('WP_DEBUG_LOG', true); require_once ABSPATH . 'wp-settings.php';", "wp-content/debug.log", ""},
		{"<?php /* define('WP_DEBUG', false); */ define('WP_DEBUG', true); define('WP_DEBUG_LOG', 'logs/wp.log');", "logs/wp.log", ""},
		{"<?php define('WP_DEBUG', false); define('WP_DEBUG_LOG', true);", "", "wordpress_logging_disabled"},
		{"<?php define('WP_DEBUG', true); define('WP_DEBUG_LOG', false);", "", "wordpress_logging_disabled"},
		{"<?php // define('WP_DEBUG', true);\n define('WP_DEBUG_LOG', true);", "", "wordpress_logging_disabled"},
		{"<?php define('WP_DEBUG', getenv('DEBUG')); define('WP_DEBUG_LOG', true);", "", "wordpress_logging_unknown"},
		{"<?php if (false) { define('WP_DEBUG', true); } define('WP_DEBUG_LOG', true);", "", "wordpress_logging_unknown"},
		{"<?php define('WP_DEBUG', true); define('WP_DEBUG', false); define('WP_DEBUG_LOG', true);", "", "wordpress_logging_unknown"},
		{"<?php require 'env.php'; define('WP_DEBUG', true); define('WP_DEBUG_LOG', true);", "", "wordpress_logging_unknown"},
		{"<?php define('WP_DEBUG', true); define('WP_DEBUG_LOG', true); define('WP_CONTENT_DIR', '/elsewhere');", "", "wordpress_logging_unknown"},
	} {
		t.Run(tc.config, func(t *testing.T) {
			path, err := WordPressDebugLog([]byte(tc.config))
			problem := ""
			if err != nil {
				problem = err.Error()
			}
			if path != tc.path || problem != tc.problem {
				t.Fatalf("got %q %q", path, problem)
			}
		})
	}
}
