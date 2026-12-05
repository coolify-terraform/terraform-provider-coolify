"""Tests for extract-contract.py.

Run with:
    python3 -m pytest scripts/test_extract_contract.py -v
    python3 -m unittest scripts.test_extract_contract
"""

import json
import shutil
import tempfile
import unittest
from pathlib import Path

# Import the module under test (filename contains a hyphen, so use importlib).
import importlib.util

_SCRIPT = Path(__file__).resolve().parent / "extract-contract.py"
_spec = importlib.util.spec_from_file_location("extract_contract", _SCRIPT)
ec = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ec)


# ── _parse_php_value ────────────────────────────────────────────────


class TestParsePhpValue(unittest.TestCase):
    """Unit tests for _parse_php_value."""

    def test_true_lowercase(self):
        self.assertIs(ec._parse_php_value("true"), True)

    def test_true_capitalized(self):
        self.assertIs(ec._parse_php_value("True"), True)

    def test_false_lowercase(self):
        self.assertIs(ec._parse_php_value("false"), False)

    def test_false_capitalized(self):
        self.assertIs(ec._parse_php_value("False"), False)

    def test_null_lowercase(self):
        self.assertIsNone(ec._parse_php_value("null"))

    def test_null_uppercase(self):
        self.assertIsNone(ec._parse_php_value("NULL"))

    def test_single_quoted_string(self):
        self.assertEqual(ec._parse_php_value("'hello'"), "hello")

    def test_double_quoted_string(self):
        self.assertEqual(ec._parse_php_value('"world"'), "world")

    def test_integer(self):
        self.assertEqual(ec._parse_php_value("42"), 42)

    def test_negative_integer(self):
        self.assertEqual(ec._parse_php_value("-7"), -7)

    def test_float(self):
        self.assertAlmostEqual(ec._parse_php_value("3.14"), 3.14)

    def test_zero(self):
        self.assertEqual(ec._parse_php_value("0"), 0)

    def test_unrecognized_expression_returned_as_string(self):
        self.assertEqual(ec._parse_php_value("some_expr"), "some_expr")

    def test_whitespace_stripped(self):
        self.assertIs(ec._parse_php_value("  true  "), True)

    def test_empty_single_quoted_string(self):
        self.assertEqual(ec._parse_php_value("''"), "")

    def test_empty_double_quoted_string(self):
        self.assertEqual(ec._parse_php_value('""'), "")


# ── extract_fillable ────────────────────────────────────────────────


class TestExtractFillable(unittest.TestCase):
    """Unit tests for extract_fillable."""

    def test_basic_fillable(self):
        php = """<?php
class App extends Model {
    protected $fillable = ['a', 'b', 'c'];
}
"""
        self.assertEqual(ec.extract_fillable(php), ["a", "b", "c"])

    def test_multiline_fillable(self):
        php = """<?php
class App extends Model {
    protected $fillable = [
        'alpha',
        'beta',
        'gamma',
    ];
}
"""
        self.assertEqual(ec.extract_fillable(php), ["alpha", "beta", "gamma"])

    def test_no_fillable(self):
        self.assertEqual(ec.extract_fillable("<?php class X {}"), [])

    def test_empty_fillable(self):
        php = "protected $fillable = [];"
        self.assertEqual(ec.extract_fillable(php), [])

    def test_single_element(self):
        php = "protected $fillable = ['only'];"
        self.assertEqual(ec.extract_fillable(php), ["only"])


# ── extract_guarded ─────────────────────────────────────────────────


class TestExtractGuarded(unittest.TestCase):
    def test_basic(self):
        php = "protected $guarded = ['id', 'secret'];"
        self.assertEqual(ec.extract_guarded(php), ["id", "secret"])

    def test_empty(self):
        self.assertEqual(ec.extract_guarded("no guarded here"), [])


# ── extract_casts ───────────────────────────────────────────────────


class TestExtractCasts(unittest.TestCase):
    """Unit tests for extract_casts."""

    def test_method_style(self):
        php = """<?php
class App extends Model {
    protected function casts(): array {
        return [
            'is_active' => 'boolean',
            'settings' => 'encrypted',
        ];
    }
}
"""
        result = ec.extract_casts(php)
        self.assertEqual(result, {"is_active": "boolean", "settings": "encrypted"})

    def test_property_style(self):
        php = """<?php
class App extends Model {
    protected $casts = [
        'ports' => 'json',
        'is_admin' => 'boolean',
    ];
}
"""
        result = ec.extract_casts(php)
        self.assertEqual(result, {"ports": "json", "is_admin": "boolean"})

    def test_no_casts(self):
        self.assertEqual(ec.extract_casts("<?php class X {}"), {})

    def test_method_style_preferred_over_property(self):
        """When both styles exist, the method style should win."""
        php = """<?php
class App extends Model {
    protected $casts = ['a' => 'string'];
    protected function casts(): array {
        return ['b' => 'integer'];
    }
}
"""
        result = ec.extract_casts(php)
        self.assertEqual(result, {"b": "integer"})


# ── extract_hidden ──────────────────────────────────────────────────


class TestExtractHidden(unittest.TestCase):
    def test_basic(self):
        php = "protected $hidden = ['secret', 'password'];"
        self.assertEqual(ec.extract_hidden(php), ["secret", "password"])

    def test_empty(self):
        self.assertEqual(ec.extract_hidden("no hidden"), [])


# ── extract_appends ─────────────────────────────────────────────────


class TestExtractAppends(unittest.TestCase):
    def test_basic(self):
        php = "protected $appends = ['full_name'];"
        self.assertEqual(ec.extract_appends(php), ["full_name"])

    def test_empty(self):
        self.assertEqual(ec.extract_appends("nope"), [])


# ── extract_model_attributes ────────────────────────────────────────


class TestExtractModelAttributes(unittest.TestCase):
    def test_basic_defaults(self):
        php = """<?php
class App extends Model {
    protected $attributes = [
        'is_enabled' => true,
        'name' => 'default',
        'count' => 0,
    ];
}
"""
        result = ec.extract_model_attributes(php)
        self.assertIs(result["is_enabled"], True)
        self.assertEqual(result["name"], "default")
        self.assertEqual(result["count"], 0)

    def test_no_attributes(self):
        self.assertEqual(ec.extract_model_attributes("nothing"), {})


# ── parse_migration_columns ─────────────────────────────────────────


class TestParseMigrationColumns(unittest.TestCase):
    """Tests for parse_migration_columns with real temp files."""

    def setUp(self):
        self.tmpdir = Path(tempfile.mkdtemp())

    def tearDown(self):
        shutil.rmtree(self.tmpdir)

    def _write(self, name: str, content: str):
        (self.tmpdir / name).write_text(content)

    def test_create_table(self):
        self._write(
            "2024_01_01_000000_create_items_table.php",
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->id();
    $table->string('name', 100);
    $table->boolean('active')->default(true);
    $table->text('description')->nullable();
    $table->integer('count')->default(0);
    $table->timestamps();
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "items")
        self.assertEqual(cols["name"]["type"], "string")
        self.assertEqual(cols["name"]["max_length"], 100)
        self.assertFalse(cols["name"]["nullable"])

        self.assertEqual(cols["active"]["type"], "boolean")
        self.assertIs(cols["active"]["default"], True)

        self.assertEqual(cols["description"]["type"], "text")
        self.assertTrue(cols["description"]["nullable"])

        self.assertEqual(cols["count"]["type"], "integer")
        self.assertEqual(cols["count"]["default"], 0)

        # timestamps() should add created_at / updated_at
        self.assertIn("created_at", cols)
        self.assertIn("updated_at", cols)
        self.assertTrue(cols["created_at"]["nullable"])

    def test_alter_table_adds_column(self):
        self._write(
            "2024_01_01_000000_create_items_table.php",
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->string('name');
});
""",
        )
        self._write(
            "2024_02_01_000000_add_status_to_items.php",
            """<?php
Schema::table('items', function (Blueprint $table) {
    $table->string('status')->default('pending');
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "items")
        self.assertIn("name", cols)
        self.assertIn("status", cols)
        self.assertEqual(cols["status"]["default"], "pending")

    def test_drop_column(self):
        self._write(
            "2024_01_01_000000_create_items_table.php",
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->string('name');
    $table->string('old_field');
});
""",
        )
        self._write(
            "2024_02_01_000000_drop_old_field.php",
            """<?php
Schema::table('items', function (Blueprint $table) {
    $table->dropColumn('old_field');
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "items")
        self.assertIn("name", cols)
        self.assertNotIn("old_field", cols)

    def test_drop_column_array(self):
        self._write(
            "2024_01_01_000000_create_items_table.php",
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->string('a');
    $table->string('b');
    $table->string('c');
});
""",
        )
        self._write(
            "2024_02_01_000000_drop_columns.php",
            """<?php
Schema::table('items', function (Blueprint $table) {
    $table->dropColumn(['a', 'b']);
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "items")
        self.assertNotIn("a", cols)
        self.assertNotIn("b", cols)
        self.assertIn("c", cols)

    def test_string_default_max_length(self):
        """String without explicit length gets 255."""
        self._write(
            "2024_01_01_000000_create_items_table.php",
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->string('title');
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "items")
        self.assertEqual(cols["title"]["max_length"], 255)

    def test_enum_values(self):
        self._write(
            "2024_01_01_000000_create_items_table.php",
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->enum('color', ['red', 'green', 'blue']);
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "items")
        self.assertEqual(cols["color"]["type"], "enum")
        self.assertEqual(cols["color"]["enum_values"], ["red", "green", "blue"])

    def test_soft_deletes(self):
        self._write(
            "2024_01_01_000000_create_items_table.php",
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->string('name');
    $table->softDeletes();
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "items")
        self.assertIn("deleted_at", cols)
        self.assertTrue(cols["deleted_at"]["nullable"])

    def test_no_matching_migration(self):
        self._write(
            "2024_01_01_000000_create_other_table.php",
            """<?php
Schema::create('other', function (Blueprint $table) {
    $table->string('x');
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "items")
        self.assertEqual(cols, {})

    def test_application_settings_skipped_for_applications(self):
        """Ensure 'application_settings' files are skipped when table is 'applications'."""
        self._write(
            "2024_01_01_create_applications_table.php",
            """<?php
Schema::create('applications', function (Blueprint $table) {
    $table->string('name');
});
""",
        )
        self._write(
            "2024_02_01_create_application_settings_table.php",
            """<?php
Schema::create('application_settings', function (Blueprint $table) {
    $table->boolean('is_git_lfs_enabled')->default(false);
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "applications")
        self.assertIn("name", cols)
        self.assertNotIn("is_git_lfs_enabled", cols)

    def test_foreign_id(self):
        self._write(
            "2024_01_01_000000_create_items_table.php",
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->foreignId('team_id');
});
""",
        )
        cols = ec.parse_migration_columns(self.tmpdir, "items")
        self.assertEqual(cols["team_id"]["type"], "bigInteger")


# ── extract_enums ───────────────────────────────────────────────────


class TestExtractEnums(unittest.TestCase):
    def setUp(self):
        self.tmpdir = Path(tempfile.mkdtemp())
        self.enums_dir = self.tmpdir / "Enums"
        self.enums_dir.mkdir()

    def tearDown(self):
        shutil.rmtree(self.tmpdir)

    def test_basic_enum(self):
        (self.enums_dir / "ProxyTypes.php").write_text(
            """<?php
namespace App\\Enums;

enum ProxyTypes: string {
    case TRAEFIK = 'traefik';
    case CADDY = 'caddy';
    case NGINX = 'nginx';
}
"""
        )
        result = ec.extract_enums(self.tmpdir)
        self.assertEqual(result["ProxyTypes"], ["traefik", "caddy", "nginx"])

    def test_no_enums_dir(self):
        empty = Path(tempfile.mkdtemp())
        try:
            self.assertEqual(ec.extract_enums(empty), {})
        finally:
            shutil.rmtree(empty)

    def test_non_enum_php_skipped(self):
        (self.enums_dir / "Helper.php").write_text(
            "<?php class Helper { public function foo() {} }"
        )
        result = ec.extract_enums(self.tmpdir)
        self.assertEqual(result, {})


# ── extract_request_gates ───────────────────────────────────────────


class TestExtractRequestGates(unittest.TestCase):
    def test_domain_conflict_gate_includes_callee_domains(self):
        php = """<?php
class ApplicationsController {
    private function create_application(Request $request) {
        $allowedFields = ['name', 'domains', 'docker_compose_domains', 'force_domain_override'];
        $return = $this->validateDataApplications($request, $server);
        if ($duplicates->isNotEmpty() && ! $request->boolean('force_domain_override')) {
            $errors[] = 'Use force_domain_override=true to proceed.';
        }
        if ($request->has('docker_compose_domains')) {
            $raw = $request->docker_compose_domains;
        }
    }
    private function validateDataApplications(Request $request, Server $server) {
        if ($request->has('domains')) {
            $urls = $request->domains;
            if ($result['hasConflicts'] && ! $request->boolean('force_domain_override')) {
                return response()->json([
                    'message' => 'Domain conflicts detected. Use force_domain_override=true to proceed.',
                ], 409);
            }
        }
    }
    public function update_by_uuid(Request $request) {
        $allowedFields = ['domains', 'force_domain_override'];
        if ($request->has('domains') && ! $request->boolean('force_domain_override')) {
            return response()->json([
                'message' => 'Domain conflicts detected. Use force_domain_override=true to proceed.',
            ], 409);
        }
    }
}
"""
        allowed = ec.extract_allowed_fields(php)
        gates = ec.extract_request_gates(php, allowed)
        by_method = {g["method"]: g for g in gates}
        self.assertEqual(
            by_method["create_application"]["same_request_fields"],
            ["docker_compose_domains", "domains"],
        )
        self.assertEqual(by_method["create_application"]["flag"], "force_domain_override")
        self.assertEqual(by_method["update_by_uuid"]["same_request_fields"], ["domains"])
        self.assertNotIn("validateDataApplications", by_method)

    def test_unrelated_boolean_is_not_a_gate(self):
        php = """<?php
class ServicesController {
    public function create_service(Request $request) {
        $allowedFields = ['urls', 'force_domain_override', 'is_container_label_escape_enabled'];
        if ($request->has('is_container_label_escape_enabled')) {
            $service->is_container_label_escape_enabled = $request->boolean('is_container_label_escape_enabled');
        }
        if ($request->has('urls')) {
            $urlResult = $this->applyServiceUrls($service, $request->urls, $teamId, $request->boolean('force_domain_override'));
            return response()->json([
                'message' => 'Domain conflicts detected. Use force_domain_override=true to proceed.',
            ], 409);
        }
    }
}
"""
        allowed = ec.extract_allowed_fields(php)
        gates = ec.extract_request_gates(php, allowed)
        self.assertEqual(len(gates), 1)
        self.assertEqual(gates[0]["flag"], "force_domain_override")
        self.assertEqual(gates[0]["same_request_fields"], ["urls"])


# ── extract_allowed_fields ──────────────────────────────────────────


class TestExtractAllowedFields(unittest.TestCase):
    def test_basic(self):
        php = """<?php
class FooController {
    public function update(Request $request, $id) {
        $allowedFields = ['name', 'description', 'port'];
        // ...
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["update"], ["name", "description", "port"])

    def test_allowed_alias_used_by_destinations_controller(self):
        # DestinationsController uses $allowed instead of $allowedFields.
        php = """<?php
class DestinationsController {
    public function create(Request $request, string $server_uuid) {
        $allowed = ['name', 'network', 'type'];
        $extra = array_diff(array_keys($request->all()), $allowed);
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["create"], ["name", "network", "type"])

    def test_multiple_methods(self):
        php = """<?php
class FooController {
    public function store(Request $r) {
        $allowedFields = ['a'];
    }
    public function update(Request $r) {
        $allowedFields = ['b', 'c'];
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["store"], ["a"])
        self.assertEqual(result["update"], ["b", "c"])

    def test_union_reassigned_allowed_fields_in_same_method(self):
        # DatabasesController::update_by_uuid assigns a combined list, then
        # overwrites $allowedFields inside each engine switch arm.
        php = """<?php
class DatabasesController {
    public function update_by_uuid(Request $request) {
        $allowedFields = ['name', 'description', 'postgres_user', 'mysql_user'];
        switch ($database->type()) {
            case 'standalone-postgresql':
                $allowedFields = ['name', 'description', 'postgres_user'];
                break;
            case 'standalone-mysql':
                $allowedFields = ['name', 'description', 'mysql_user', 'health_check_enabled'];
                break;
        }
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(
            result["update_by_uuid"],
            [
                "name",
                "description",
                "postgres_user",
                "mysql_user",
                "health_check_enabled",
            ],
        )

    def test_array_merge(self):
        php = """<?php
class FooController {
    public function update(Request $r) {
        $allowedFields = ['name', 'description'];
        $allowedFields = array_merge($allowedFields, ['health_check_enabled', 'health_check_interval']);
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(
            result["update"],
            ["name", "description", "health_check_enabled", "health_check_interval"],
        )

    def test_array_merge_without_base_assignment(self):
        php = """<?php
class FooController {
    public function update(Request $r) {
        $allowedFields = array_merge($allowedFields, ['extra_field']);
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["update"], ["extra_field"])

    def test_validate_helper_aliased_to_public_caller(self):
        # VolumeBackupsController::upsert calls validateUpsertRequest which owns
        # $allowedFields; public write surface must not be lost in extract.
        php = """<?php
class VolumeBackupsController {
    public function upsert(Request $request) {
        $this->validateUpsertRequest($request);
    }
    private function validateUpsertRequest(Request $request) {
        $allowedFields = ['frequency', 'enabled', 'timeout'];
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["validateUpsertRequest"], ["frequency", "enabled", "timeout"])
        self.assertEqual(result["upsert"], ["frequency", "enabled", "timeout"])

    def test_default_parameter_does_not_swallow_validation_text(self):
        # TagsController declares array $allowedFields = ['name'] on the
        # helper signature. The next ]; in the function is a return, and a
        # DOTALL match used to record validation sentences as fields.
        php = """<?php
class TagsController {
    private function validateTagWriteRequest(Request $request, array $allowedFields = ['name']): array|JsonResponse
    {
        $validator = Validator::make($request->all(), [
            'name' => 'required|string|min:2|max:255',
        ]);
        $errors->add($field, 'This field is not allowed.');
        return ['name' => $name];
    }
    public function create(Request $request) {
        $this->validateTagWriteRequest($request);
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["validateTagWriteRequest"], ["name"])
        self.assertEqual(result["create"], ["name"])

    def test_validate_call_fills_method_without_allowed_fields(self):
        php = """<?php
class CloudInitScriptsController {
    public function create(Request $request) {
        $validated = $request->validate([
            'script' => 'required|string',
        ]);
    }
    public function update(Request $request) {
        $allowedFields = ['name', 'description'];
        $request->validate([
            'script' => 'required|string',
        ]);
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["create"], ["script"])
        self.assertEqual(result["update"], ["name", "description"])

    def test_run_keeps_custom_validator_keys(self):
        php = """<?php
class ServerDockerCleanupController {
    public function run(Request $request) {
        customApiValidator($request->all(), [
            'delete_unused_volumes' => 'boolean',
            'delete_unused_networks' => 'boolean',
        ]);
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(
            result["run"],
            ["delete_unused_volumes", "delete_unused_networks"],
        )

    def test_non_identifier_field_fails_extraction(self):
        php = """<?php
class TagsController {
    public function update(Request $request) {
        $allowedFields = ['name', 'This field is not allowed.'];
    }
}
"""
        with self.assertRaises(ValueError):
            ec.extract_allowed_fields(php)

    def test_channel_config_rules_mapped_to_update_methods(self):
        # NotificationsController (v4.3+) puts write fields in channelConfig()
        # match arms, not $allowedFields.
        php = """<?php
class NotificationsController {
    private function channelConfig(string $channel): array
    {
        return match ($channel) {
            'email' => [
                'model' => EmailNotificationSettings::class,
                'rules' => [
                    'smtp_enabled' => 'sometimes|boolean',
                    'smtp_host' => 'sometimes|nullable|string|max:255',
                    'smtp_port' => 'sometimes|nullable|integer|min:1|max:65535',
                ],
            ],
            'discord' => [
                'model' => DiscordNotificationSettings::class,
                'rules' => [
                    'discord_enabled' => 'sometimes|boolean',
                    'discord_webhook_url' => ['sometimes', 'nullable', 'string'],
                    'discord_ping_enabled' => 'sometimes|boolean',
                ],
            ],
        };
    }
    public function update_email(Request $request): JsonResponse
    {
        return $this->updateChannel($request, 'email');
    }
    public function update_discord(Request $request): JsonResponse
    {
        return $this->updateChannel($request, 'discord');
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(
            result["update_email"],
            ["smtp_enabled", "smtp_host", "smtp_port"],
        )
        self.assertEqual(
            result["update_discord"],
            ["discord_enabled", "discord_webhook_url", "discord_ping_enabled"],
        )

    def test_extract_channel_config_rules_direct(self):
        php = """<?php
private function channelConfig(string $channel): array {
    return match ($channel) {
        'webhook' => [
            'model' => WebhookNotificationSettings::class,
            'rules' => [
                'webhook_enabled' => 'sometimes|boolean',
                'webhook_url' => 'sometimes|nullable|string',
            ],
        ],
    };
}
"""
        rules = ec.extract_channel_config_rules(php)
        self.assertEqual(rules["webhook"], ["webhook_enabled", "webhook_url"])

    def test_const_fields_without_allowed_fields(self):
        # InstanceEmailSettingsController lists SMTP/Resend keys in
        # private const FIELDS and never assigns $allowedFields.
        php = """<?php
class InstanceEmailSettingsController {
    private const FIELDS = [
        'smtp_enabled', 'smtp_from_address', 'smtp_host', 'resend_enabled',
    ];

    public function show(): JsonResponse {
        return response()->json(Arr::only($settings->toArray(), self::FIELDS));
    }

    public function update(Request $request): JsonResponse {
        $settings->fill($validator->validated());
        return response()->json(Arr::only($settings->toArray(), self::FIELDS));
    }
}
"""
        result = ec.extract_allowed_fields(php)
        want = [
            "smtp_enabled",
            "smtp_from_address",
            "smtp_host",
            "resend_enabled",
        ]
        self.assertEqual(result["update"], want)
        self.assertEqual(result["show"], want)

    def test_backup_config_fields_mapped_to_create_and_update_backup(self):
        # DatabasesController create_backup / update_backup own the write
        # list in $backupConfigFields and never assign $allowedFields (#847).
        php = """<?php
class DatabasesController {
    public function create_backup(Request $request) {
        $backupConfigFields = [
            'save_s3', 'enabled', 'dump_all', 'frequency', 'timeout',
            'missing_backup_notification_days',
        ];
        $extraFields = array_diff(array_keys($request->all()), $backupConfigFields, ['backup_now']);
        $backupData = $request->only($backupConfigFields);
    }
    public function update_backup(Request $request) {
        $backupConfigFields = [
            'save_s3', 'enabled', 'dump_all', 'frequency', 'timeout',
            'missing_backup_notification_days',
        ];
        $backupData = $request->only($backupConfigFields);
    }
}
"""
        result = ec.extract_allowed_fields(php)
        want = [
            "save_s3",
            "enabled",
            "dump_all",
            "frequency",
            "timeout",
            "missing_backup_notification_days",
        ]
        self.assertEqual(result["create_backup"], want)
        self.assertEqual(result["update_backup"], want)

    def test_backup_config_fields_does_not_invent_missing_days(self):
        # Coolify < v4.3.18 and v4.4-rc.1 omit missing_backup_notification_days.
        php = """<?php
class DatabasesController {
    public function create_backup(Request $request) {
        $backupConfigFields = ['save_s3', 'enabled', 'frequency', 'timeout'];
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["create_backup"], ["save_s3", "enabled", "frequency", "timeout"])
        self.assertNotIn("missing_backup_notification_days", result["create_backup"])

    def test_self_const_spread_expanded(self):
        # ApplicationsController (v4.2+) ends $allowedFields with
        # ...self::APPLICATION_SETTING_FIELDS. Without expansion the contract
        # understates the public write surface (#661).
        php = """<?php
class ApplicationsController {
    private const APPLICATION_SETTING_FIELDS = [
        'is_git_submodules_enabled',
        'is_gzip_enabled',
        'stop_grace_period',
    ];

    public function update_by_uuid(Request $request) {
        $allowedFields = ['name', 'description', ...self::APPLICATION_SETTING_FIELDS];
    }

    public function create_application(Request $request) {
        $allowedFields = ['project_uuid', 'name', ...self::APPLICATION_SETTING_FIELDS];
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(
            result["update_by_uuid"],
            [
                "name",
                "description",
                "is_git_submodules_enabled",
                "is_gzip_enabled",
                "stop_grace_period",
            ],
        )
        self.assertEqual(
            result["create_application"],
            [
                "project_uuid",
                "name",
                "is_git_submodules_enabled",
                "is_gzip_enabled",
                "stop_grace_period",
            ],
        )

    def test_static_const_spread_expanded(self):
        php = """<?php
class Foo {
    protected const EXTRA = ['a', 'b'];
    public function update(Request $r) {
        $allowedFields = ['name', ...static::EXTRA];
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["update"], ["name", "a", "b"])

    def test_unknown_const_spread_skipped(self):
        php = """<?php
class Foo {
    public function update(Request $r) {
        $allowedFields = ['name', ...self::MISSING_CONST];
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["update"], ["name"])

    def test_spread_does_not_duplicate_literals(self):
        php = """<?php
class Foo {
    private const EXTRA = ['name', 'other'];
    public function update(Request $r) {
        $allowedFields = ['name', ...self::EXTRA];
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(result["update"], ["name", "other"])

    def test_no_spread_unchanged_on_old_controller(self):
        # Coolify < 4.2.0 has no APPLICATION_SETTING_FIELDS; allow lists stay
        # literal-only and must not invent settings fields.
        php = """<?php
class ApplicationsController {
    public function update_by_uuid(Request $request) {
        $allowedFields = ['name', 'is_preserve_repository_enabled'];
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(
            result["update_by_uuid"],
            ["name", "is_preserve_repository_enabled"],
        )
        self.assertNotIn("is_gzip_enabled", result["update_by_uuid"])

    def test_connection_fields_spread_and_validate_body_argument(self):
        php = """<?php
class S3StoragesController {
    private function connectionFields($type): array {
        return match ($type) {
            's3' => ['endpoint', 'bucket', 'region', 'key', 'secret', 'use_path_style_endpoint', 'skip_tls_verification'],
            'sftp' => ['endpoint', 'key', 'secret', 'private_key_uuid'],
            default => ['endpoint', 'key', 'secret'],
        };
    }
    private function validateBody(array $body, array $allowedFields, array $rules): mixed {
        return null;
    }
    public function store(Request $request) {
        $connectionFields = $this->connectionFields($type);
        $this->validateBody($body, ['type', 'name', 'description', 'is_usable', ...$connectionFields], []);
    }
    public function update(Request $request) {
        $allowedFields = ['name', 'description', 'is_usable', ...$this->connectionFields($storage->type)];
        $this->validateBody($body, $allowedFields, []);
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertEqual(
            result["store"],
            [
                "type",
                "name",
                "description",
                "is_usable",
                "endpoint",
                "bucket",
                "region",
                "key",
                "secret",
                "use_path_style_endpoint",
                "skip_tls_verification",
                "private_key_uuid",
            ],
        )
        self.assertEqual(
            result["update"],
            [
                "name",
                "description",
                "is_usable",
                "endpoint",
                "bucket",
                "region",
                "key",
                "secret",
                "use_path_style_endpoint",
                "skip_tls_verification",
                "private_key_uuid",
            ],
        )

    def test_validate_body_rules_are_not_an_allow_list(self):
        php = """<?php
class DnsController {
    private function validateBody(Request $request, array $rules): mixed {
        return null;
    }
    private function create(Request $request): mixed {
        $body = $this->validateBody($request, [
            'hostname' => ['required', 'string', 'max:255'],
        ]);
        return $body;
    }
}
"""
        result = ec.extract_allowed_fields(php)
        self.assertNotIn("create", result)


class TestExtractPhpStringListConstants(unittest.TestCase):
    def test_private_const_array(self):
        php = """<?php
class C {
    private const APPLICATION_SETTING_FIELDS = [
        'is_gzip_enabled',
        'stop_grace_period',
    ];
}
"""
        result = ec.extract_php_string_list_constants(php)
        self.assertEqual(
            result["APPLICATION_SETTING_FIELDS"],
            ["is_gzip_enabled", "stop_grace_period"],
        )


# ── _clean_rule ─────────────────────────────────────────────────────


class TestCleanRule(unittest.TestCase):
    def test_pipe_joined(self):
        self.assertEqual(ec._clean_rule("'required', 'string'"), "required|string")

    def test_plain_string_fallback(self):
        self.assertEqual(ec._clean_rule("required"), "required")

    def test_empty(self):
        self.assertEqual(ec._clean_rule(""), "")


# ── extract_validation_patterns ─────────────────────────────────────


class TestExtractValidationPatterns(unittest.TestCase):
    def test_inline_regex_literal_is_stored(self):
        # Coolify ValidationPatterns.php returns literals such as
        # 'regex:/^\d*\.?\d+$/'. findall with one group yields strings.
        with tempfile.TemporaryDirectory() as tmp:
            app = Path(tmp)
            support = app / "Support"
            support.mkdir()
            (support / "ValidationPatterns.php").write_text(
                r"""<?php
class ValidationPatterns {
    const NAME_PATTERN = '/^[a-z]+$/';
    const DESCRIPTION_PATTERN = '/^[\p{L}\'\"+=]+$/u';
    public static function ratio(): array {
        return ['string', 'regex:/^\d*\.?\d+$/'];
    }
    public static function listOfInts(): array {
        return ['string', 'regex:/^(\d+)(,\d+)*$/'];
    }
}
""",
                encoding="utf-8",
            )
            got = ec.extract_validation_patterns(app)
        self.assertEqual(got["NAME_PATTERN"], "/^[a-z]+$/")
        self.assertIn(r"/^\d*\.?\d+$/", set(got.values()))
        self.assertIn(r"/^(\d+)(,\d+)*$/", set(got.values()))


# ── extract_validation_rules ────────────────────────────────────────


class TestExtractValidationRules(unittest.TestCase):
    def test_basic(self):
        php = """<?php
class Ctrl {
    public function store(Request $request) {
        $request->validate([
            'name' => ['required', 'string'],
        ]);
    }
}
"""
        result = ec.extract_validation_rules(php)
        self.assertIn("store", result)
        self.assertEqual(result["store"]["name"], "required|string")


# ── build_model_contract ────────────────────────────────────────────


class TestBuildModelContract(unittest.TestCase):
    def setUp(self):
        self.tmpdir = Path(tempfile.mkdtemp())
        self.migration_dir = self.tmpdir / "migrations"
        self.migration_dir.mkdir()

    def tearDown(self):
        shutil.rmtree(self.tmpdir)

    def test_basic_contract(self):
        model_file = self.tmpdir / "Item.php"
        model_file.write_text(
            """<?php
class Item extends Model {
    protected $fillable = ['name', 'active'];
    protected $hidden = ['token'];
    protected function casts(): array {
        return ['active' => 'boolean'];
    }
}
"""
        )
        (self.migration_dir / "2024_01_01_create_items_table.php").write_text(
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->string('name');
    $table->boolean('active')->default(true);
    $table->string('token');
});
"""
        )
        contract = ec.build_model_contract(model_file, self.migration_dir, "items")
        self.assertEqual(contract["table"], "items")
        self.assertEqual(contract["fillable"], ["name", "active"])
        self.assertEqual(contract["hidden"], ["token"])
        self.assertIn("name", contract["fields"])
        self.assertIn("active", contract["fields"])
        self.assertTrue(contract["fields"]["active"]["fillable"])
        self.assertIs(contract["fields"]["active"]["default"], True)
        self.assertEqual(contract["fields"]["active"]["cast"], "boolean")
        # token is in migration columns but not fillable
        self.assertIn("token", contract["fields"])
        self.assertFalse(contract["fields"]["token"]["fillable"])

    def test_internal_fields_excluded(self):
        model_file = self.tmpdir / "Item.php"
        model_file.write_text(
            """<?php
class Item extends Model {
    protected $fillable = ['name'];
}
"""
        )
        (self.migration_dir / "2024_01_01_create_items_table.php").write_text(
            """<?php
Schema::create('items', function (Blueprint $table) {
    $table->string('name');
    $table->timestamps();
    $table->softDeletes();
});
"""
        )
        contract = ec.build_model_contract(model_file, self.migration_dir, "items")
        for internal in ("id", "created_at", "updated_at", "deleted_at", "team_id"):
            self.assertNotIn(internal, contract["fields"])


# ── Integration: extract_contract ───────────────────────────────────


class TestExtractContractIntegration(unittest.TestCase):
    """End-to-end test with a minimal Coolify-like directory layout."""

    def setUp(self):
        self.root = Path(tempfile.mkdtemp())
        # Minimal directory structure
        (self.root / "app" / "Models").mkdir(parents=True)
        (self.root / "app" / "Http" / "Controllers" / "Api").mkdir(parents=True)
        (self.root / "app" / "Enums").mkdir(parents=True)
        (self.root / "database" / "migrations").mkdir(parents=True)
        (self.root / "bootstrap" / "helpers").mkdir(parents=True)

        # Model
        (self.root / "app" / "Models" / "Application.php").write_text(
            """<?php
namespace App\\Models;

class Application extends Model {
    protected $fillable = [
        'name',
        'git_repository',
        'description',
    ];
    protected $hidden = ['private_key'];
    protected $appends = ['status'];
    protected function casts(): array {
        return [
            'ports_mappings' => 'json',
        ];
    }
}
"""
        )

        # Migration
        (
            self.root / "database" / "migrations" / "2024_01_01_create_applications_table.php"
        ).write_text(
            """<?php
Schema::create('applications', function (Blueprint $table) {
    $table->id();
    $table->string('name');
    $table->string('git_repository')->nullable();
    $table->text('description')->nullable();
    $table->string('private_key')->nullable();
    $table->json('ports_mappings')->nullable();
    $table->timestamps();
});
"""
        )

        # Controller
        (self.root / "app" / "Http" / "Controllers" / "Api" / "ApplicationsController.php").write_text(
            """<?php
class ApplicationsController {
    public function update(Request $request, $uuid) {
        $allowedFields = ['name', 'git_repository', 'description'];
    }
}
"""
        )

        # Enum
        (self.root / "app" / "Enums" / "BuildPackTypes.php").write_text(
            """<?php
namespace App\\Enums;

enum BuildPackTypes: string {
    case NIXPACKS = 'nixpacks';
    case DOCKERFILE = 'dockerfile';
    case DOCKERCOMPOSE = 'dockercompose';
}
"""
        )

    def tearDown(self):
        shutil.rmtree(self.root)

    def test_full_extraction(self):
        contract = ec.extract_contract(str(self.root), version="v4.0.0-test")

        # Metadata
        self.assertEqual(contract["version"], "v4.0.0-test")
        self.assertIn("extracted_at", contract)

        # Model
        self.assertIn("Application", contract["models"])
        app = contract["models"]["Application"]
        self.assertEqual(app["table"], "applications")
        self.assertEqual(app["fillable"], ["name", "git_repository", "description"])
        self.assertEqual(app["hidden"], ["private_key"])
        self.assertEqual(app["appends"], ["status"])
        self.assertIn("name", app["fields"])
        self.assertIn("git_repository", app["fields"])
        self.assertTrue(app["fields"]["git_repository"]["nullable"])
        self.assertEqual(app["fields"]["ports_mappings"]["cast"], "json")
        # Internal fields excluded
        self.assertNotIn("id", app["fields"])
        self.assertNotIn("created_at", app["fields"])

        # Endpoint
        self.assertIn("ApplicationsController::update", contract["endpoints"])
        self.assertEqual(
            contract["endpoints"]["ApplicationsController::update"]["allowed_fields"],
            ["name", "git_repository", "description"],
        )

        # Enum
        self.assertIn("BuildPackTypes", contract["enums"])
        self.assertEqual(
            contract["enums"]["BuildPackTypes"],
            ["nixpacks", "dockerfile", "dockercompose"],
        )

    def test_missing_models_dir_exits(self):
        empty = Path(tempfile.mkdtemp())
        try:
            with self.assertRaises(SystemExit):
                ec.extract_contract(str(empty))
        finally:
            shutil.rmtree(empty)

    def test_output_is_valid_json(self):
        contract = ec.extract_contract(str(self.root))
        # Round-trip through JSON serialization
        serialized = json.dumps(contract)
        deserialized = json.loads(serialized)
        self.assertEqual(contract, deserialized)


# ── response shapes and route surface ───────────────────────────────


_BACKUP_EXECUTIONS_WRAPPED = """
<?php
class DatabasesController {
    public function list_backup_executions(Request $request)
    {
        $executions = $backup->executions()->orderBy('created_at', 'desc')->get()->map(function ($execution) {
            return ['uuid' => $execution->uuid];
        });
        return response()->json([
            'executions' => $executions,
        ]);
    }
}
"""

_BACKUP_EXECUTIONS_ARRAY = """
<?php
class DatabasesController {
    public function list_backup_executions(Request $request)
    {
        [$executions, $headers] = apiPaginate($backup->executions()->orderBy('created_at', 'desc'), $request);
        $executions = $executions->map(function ($execution) {
            return ['uuid' => $execution->uuid];
        });
        return response()->json($executions, 200, $headers);
    }
}
"""

_VULNERABILITIES_WRAPPED = """
<?php
class VulnerabilitiesController {
    public function index(Request $request): JsonResponse
    {
        if (is_null($teamId)) {
            return response()->json(['message' => 'Unauthenticated.'], 401);
        }
        $resources = TeamVulnerabilities::load((int) $teamId)->entries->map(fn ($entry) => [
            'uuid' => 'x',
        ])->values();
        return response()->json([
            'resources' => $resources,
        ]);
    }
}
"""

_VULNERABILITIES_ARRAY = """
<?php
class VulnerabilitiesController {
    public function index(Request $request): JsonResponse
    {
        $resources = TeamVulnerabilities::load((int) $teamId)->entries->map(fn ($entry) => [
            'uuid' => 'x',
        ])->values();
        if ($request->filled('page') || $request->filled('per_page')) {
            $resources = $resources->forPage(1, 50)->values();
        }
        return response()->json($resources, 200, $headers);
    }
}
"""


class TestResponseShapes(unittest.TestCase):
    def test_wrapper_object_keys(self):
        shapes = ec.extract_response_shapes(_BACKUP_EXECUTIONS_WRAPPED)
        self.assertEqual(
            shapes["list_backup_executions"],
            {"kind": "object", "keys": ["executions"]},
        )

    def test_get_map_with_inner_semicolon_is_still_an_array(self):
        php = """
        public function applications(Request $request) {
            $applications = Application::ownedByCurrentTeamAPI($teamId)
                ->when($tagName, function ($query, $tagName) {
                    $query->where('name', $tagName);
                })
                ->get()
                ->map(function ($application) {
                    return $this->removeSensitiveData($application);
                });
            return response()->json($applications);
        }
        """
        shapes = ec.extract_response_shapes(php)
        self.assertEqual(shapes["applications"]["kind"], "array")

    def test_spread_keeps_literal_keys(self):
        php = """
        public function persistSchedule() {
            return response()->json([
                'message' => 'updated',
                ...$this->responseData($backup),
            ], 200);
        }
        """
        shapes = ec.extract_response_shapes(php)
        self.assertEqual(shapes["persistSchedule"]["keys"], ["message"])
        self.assertTrue(shapes["persistSchedule"]["spread"])

    def test_paginated_body_is_array(self):
        shapes = ec.extract_response_shapes(_BACKUP_EXECUTIONS_ARRAY)
        self.assertEqual(shapes["list_backup_executions"]["kind"], "array")

    def test_error_status_does_not_hide_success_object(self):
        shapes = ec.extract_response_shapes(_VULNERABILITIES_WRAPPED)
        self.assertEqual(shapes["index"], {"kind": "object", "keys": ["resources"]})

    def test_values_collection_is_array(self):
        shapes = ec.extract_response_shapes(_VULNERABILITIES_ARRAY)
        self.assertEqual(shapes["index"]["kind"], "array")

    def test_surface_diff_sees_wrapper_removal_and_new_route(self):
        old = {
            "routes": [
                {
                    "method": "GET",
                    "path": "/databases/{uuid}/backups/{scheduled_backup_uuid}/executions",
                    "controller": "DatabasesController",
                    "action": "list_backup_executions",
                }
            ],
            "responses": {
                "DatabasesController::list_backup_executions": {
                    "kind": "object",
                    "keys": ["executions"],
                }
            },
        }
        new = {
            "routes": old["routes"]
            + [
                {
                    "method": "GET",
                    "path": "/servers/{uuid}/metrics",
                    "controller": "ServersController",
                    "action": "metrics",
                }
            ],
            "responses": {
                "DatabasesController::list_backup_executions": {
                    "kind": "array",
                    "keys": [],
                }
            },
        }
        changes, lines = ec.diff_api_surface(old, new)
        self.assertEqual(changes, 2)
        text = "\n".join(lines)
        self.assertIn("~ response DatabasesController::list_backup_executions", text)
        self.assertIn("object keys [executions] -> array", text)
        self.assertIn("+ route GET /servers/{uuid}/metrics", text)

    def test_missing_responses_key_is_not_a_mass_addition(self):
        old = {"routes": []}
        new = {
            "routes": [],
            "responses": {"DatabasesController::index": {"kind": "array", "keys": []}},
        }
        changes, lines = ec.diff_api_surface(old, new)
        self.assertEqual(changes, 0)
        self.assertEqual(lines, [])


# ── _handle_special_column ──────────────────────────────────────────


class TestHandleSpecialColumn(unittest.TestCase):
    def test_morphs(self):
        columns = {}
        ec._handle_special_column("morphs", "commentable", columns)
        self.assertIn("commentable_type", columns)
        self.assertIn("commentable_id", columns)
        self.assertFalse(columns["commentable_type"]["nullable"])
        self.assertEqual(columns["commentable_id"]["type"], "bigInteger")

    def test_nullable_morphs(self):
        columns = {}
        ec._handle_special_column("nullableMorphs", "taggable", columns)
        self.assertTrue(columns["taggable_type"]["nullable"])
        self.assertTrue(columns["taggable_id"]["nullable"])


if __name__ == "__main__":
    unittest.main()
