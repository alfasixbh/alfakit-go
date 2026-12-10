<?php

/*
 * Converts AlfaKit's PHP language files into the JSON the Go module embeds (i18n.go):
 *
 *   lang/<locale>.json   {"<group>": {...lines}} for every file of the `alfakit::` namespace
 *                        (English from packages/alfakit/resources/lang/en, the other languages
 *                        from packages/translations/lang/<locale>)
 *   lang/locales.json    {"<code>": {"label", "direction", "firstDayOfWeek"}} from ICU, so the
 *                        module needs no ICU of its own
 *   lang/validation/<locale>.json
 *                        {"required": "…", "max.string": "…"} Laravel's validation messages for
 *                        every language AlfaKit ships except English, from Laravel Lang
 *                        (laravel-lang/lang, MIT, see lang/validation/LICENSE): the lines of
 *                        `locales/<locale>/php.json` whose keys are in Laravel's own
 *                        `validation.php` (`source/framework/13.x`), without `attributes` and
 *                        `custom`. They are what `php artisan lang:add <locale>` publishes into
 *                        an app's `lang/<locale>/validation.php`, which PHP AlfaKit's messages
 *                        come from. English stays Laravel Go's own messages.
 *
 * Run it again after the PHP strings change:
 *
 *   ALFAKIT_PATH=~/Herd/alfakit php lang/generate.php
 *
 * and, to refresh the validation messages, point LARAVEL_LANG_PATH at an installed
 * laravel-lang/lang (any app's vendor/laravel-lang/lang after `composer require
 * laravel-lang/common --dev`):
 *
 *   ALFAKIT_PATH=~/Herd/alfakit LARAVEL_LANG_PATH=/path/to/vendor/laravel-lang/lang php lang/generate.php
 */

declare(strict_types=1);

$root = rtrim((string) (getenv('ALFAKIT_PATH') ?: getenv('HOME').'/Herd/alfakit'), '/');
$out = __DIR__;

$sources = ['en' => "{$root}/packages/alfakit/resources/lang/en"];

foreach (glob("{$root}/packages/translations/lang/*", GLOB_ONLYDIR) ?: [] as $dir) {
    $sources[basename($dir)] = $dir;
}

if (! is_dir($sources['en'])) {
    fwrite(STDERR, "AlfaKit not found at {$root} (set ALFAKIT_PATH)\n");
    exit(1);
}

ksort($sources);

$flags = JSON_PRETTY_PRINT | JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES;
$locales = [];

foreach ($sources as $locale => $dir) {
    $groups = [];

    foreach (glob("{$dir}/*.php") ?: [] as $file) {
        $lines = require $file;
        $groups[basename($file, '.php')] = $lines;
    }

    ksort($groups);
    file_put_contents("{$out}/{$locale}.json", json_encode($groups, $flags)."\n");

    $code = str_replace('-', '_', $locale);
    $label = class_exists(Locale::class) ? Locale::getDisplayName($code, $code) : $code;
    $first = class_exists(IntlCalendar::class) ? IntlCalendar::createInstance(null, $code)->getFirstDayOfWeek() - 1 : 1;
    $language = explode('_', $code)[0];

    $locales[$code] = [
        'label' => function_exists('mb_convert_case') ? mb_strtoupper(mb_substr($label, 0, 1)).mb_substr($label, 1) : $label,
        'direction' => in_array($language, ['ar', 'fa', 'he', 'ur', 'ps', 'sd', 'ug', 'yi', 'dv', 'ckb'], true) ? 'rtl' : 'ltr',
        'firstDayOfWeek' => $first,
    ];
}

file_put_contents("{$out}/locales.json", json_encode($locales, $flags)."\n");

echo 'Wrote '.count($sources)." languages to {$out}\n";

$laravelLang = rtrim((string) getenv('LARAVEL_LANG_PATH'), '/');

if ($laravelLang === '') {
    echo "LARAVEL_LANG_PATH not set: validation messages left as they are\n";
    exit(0);
}

$english = "{$laravelLang}/source/framework/13.x/validation.php";

if (! is_file($english)) {
    fwrite(STDERR, "Laravel Lang not found at {$laravelLang} (no {$english})\n");
    exit(1);
}

/** @return array<string, true> */
function validationKeys(array $lines, string $prefix = ''): array
{
    $keys = [];

    foreach ($lines as $key => $line) {
        if ($prefix === '' && in_array($key, ['attributes', 'custom'], true)) {
            continue;
        }

        if (is_array($line)) {
            $keys += validationKeys($line, "{$prefix}{$key}.");
        } else {
            $keys["{$prefix}{$key}"] = true;
        }
    }

    return $keys;
}

$keys = validationKeys(require $english);
$version = 'unknown';
$installed = dirname($laravelLang, 2).'/composer/installed.json';

if (is_file($installed)) {
    $packages = json_decode((string) file_get_contents($installed), true);

    foreach ($packages['packages'] ?? $packages as $package) {
        if (($package['name'] ?? '') === 'laravel-lang/lang') {
            $version = $package['version'];
        }
    }
}

@mkdir("{$out}/validation");
$written = 0;

foreach (array_keys($sources) as $locale) {
    if ($locale === 'en') {
        continue;
    }

    $file = "{$laravelLang}/locales/{$locale}/php.json";

    if (! is_file($file)) {
        fwrite(STDERR, "Laravel Lang has no {$locale}: its validation messages stay English\n");
        continue;
    }

    $lines = array_intersect_key(json_decode((string) file_get_contents($file), true), $keys);
    ksort($lines);
    file_put_contents("{$out}/validation/{$locale}.json", json_encode($lines, $flags)."\n");
    $written++;
}

copy("{$laravelLang}/LICENSE", "{$out}/validation/LICENSE");

echo "Wrote validation messages of {$written} languages from laravel-lang/lang {$version}\n";
