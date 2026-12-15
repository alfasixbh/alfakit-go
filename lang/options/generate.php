<?php

/*
 * Writes lang/options/lists.json, the full lists Select's Currencies(), Languages() and
 * Timezones() offer when called without codes, from ICU as PHP AlfaKit reads them:
 *
 *   currencies  {"<ISO code>": "<English name>"}: the tender currencies in use
 *               (Support\Currency::codes()), named as Currency::name($code, 'en')
 *   languages   {"<code>": ["<English name>", "<own name>"]}: ICU's languages without a
 *               region (Localization\Languages::codes()), named as Locale::getLabelIn('en')
 *               and Locale::getLabel()
 *   timezones   ["<IANA name>", …]: DateTimeZone::listIdentifiers()
 *
 * Needs PHP's intl extension. Run it again to follow a newer ICU:
 *
 *   php lang/options/generate.php
 */

function displayName(string $code, string $in): string
{
    $name = Locale::getDisplayName($code, $in);
    if (! is_string($name) || $name === $code) {
        return $code;
    }

    return mb_strtoupper(mb_substr($name, 0, 1)).mb_substr($name, 1);
}

$currencies = [];
$map = ResourceBundle::create('supplementalData', 'ICUDATA-curr', false)?->get('CurrencyMap');
foreach ($map instanceof ResourceBundle ? $map : [] as $regionCurrencies) {
    foreach ($regionCurrencies as $entry) {
        if ($entry->get('to') === null && $entry->get('tender') !== 'false') {
            $currencies[(string) $entry->get('id')] = true;
        }
    }
}
$names = ResourceBundle::create('en', 'ICUDATA-curr')->get('Currencies');
$out = [];
foreach (array_keys($currencies) as $code) {
    $entry = $names->get($code);
    $name = $entry instanceof ResourceBundle ? $entry->get(1) : null;
    $out[$code] = is_string($name) && $name !== '' ? $name : $code;
}
ksort($out);

$codes = array_values(array_unique(array_filter(ResourceBundle::getLocales('') ?: [], static fn (string $code): bool => ! str_contains($code, '_'))));
sort($codes);
$languages = [];
foreach ($codes as $code) {
    $languages[$code] = [displayName($code, 'en'), displayName($code, $code)];
}

$lists = ['currencies' => $out, 'languages' => $languages, 'timezones' => DateTimeZone::listIdentifiers()];
file_put_contents(__DIR__.'/lists.json', json_encode($lists, JSON_PRETTY_PRINT | JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES)."\n");
printf("%d currencies, %d languages, %d timezones\n", count($out), count($languages), count($lists['timezones']));
