"""Check Flint's public Context7 sample, test MCP retrieval or request a refresh."""
import argparse
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
LIBRARY = '/assurrussa/flint'
TITLE = 'Flint for Laravel Go'
SOURCE = re.compile(r'^Source:[ \t]*(\S+)[^\n]*', re.M)
FLINT_FILE = re.compile(r'https://github\.com/assurrussa/flint/blob/[^/?#]+/([^\s?#]+)')
CASES = ROOT / 'testdata/docs/context7.json'
SCORING_VERSION = 2


def request(url, data=None):
    headers = {'Accept': 'application/json, text/event-stream', 'User-Agent': 'Flint-Documentation-Tests/1.0'}
    if data:
        headers['Content-Type'] = 'application/json'
    req = urllib.request.Request(url, data=data, headers=headers)
    # The only request targets are fixed Context7 endpoints. Never send the
    # token on a redirect, in a query string, or to the result source URLs.
    if token := os.getenv('CONTEXT7_API_KEY'):
        req.add_unredirected_header('Authorization', 'Bearer ' + token)
    attempts = 1 if url.endswith('/refresh') else 3
    for attempt in range(attempts):
        try:
            with urllib.request.urlopen(req, timeout=60) as response:
                raw = response.read().decode()
            event = next((line[5:].strip() for line in raw.splitlines() if line.startswith('data:')), raw)
            return json.loads(event)
        except urllib.error.HTTPError as error:
            if error.code == 429:
                raise SystemExit('Context7 rate limit reached. Respect Retry-After and resume the saved report.') from error
            if error.code < 500 or attempt + 1 == attempts:
                raise
        except (TimeoutError, urllib.error.URLError):
            if attempt + 1 == attempts:
                raise
        time.sleep(2 ** attempt)


def mcp(tool, **arguments):
    data = {'jsonrpc': '2.0', 'id': 1, 'method': 'tools/call', 'params': {'name': tool, 'arguments': arguments}}
    message = request('https://mcp.context7.com/mcp', json.dumps(data).encode())
    result = message.get('result', {})
    text = '\n'.join(item.get('text', '') for item in result.get('content', []))
    if re.search(r'(?i)(?:rate limit|quota|request limit).{0,30}(?:exceeded|reached)', text[:300]):
        raise SystemExit('Context7 quota exhausted. Resume the saved report after the quota resets.')
    # The hosted MCP server can flag a successful search with no results as
    # isError. Record that miss and continue, but still stop on service errors.
    if ('error' not in message and tool == 'query-docs' and arguments.get('libraryId') == LIBRARY
            and text.startswith(f'No documentation in "{LIBRARY}" matched this query.')):
        return ''
    if 'error' in message or result.get('isError') or not text:
        raise SystemExit('Context7 could not complete ' + tool + '. Check service status and quota before resuming.')
    return text


def metadata():
    params = urllib.parse.urlencode({'libraryName': TITLE, 'query': 'Add a Flint admin panel to a Laravel Go host'})
    found = request('https://context7.com/api/v2/libs/search?' + params)
    library = next((item for item in found['results'] if item['id'] == LIBRARY), None)
    if library is None:
        raise SystemExit('Context7 did not return ' + LIBRARY)
    return {key: library[key] for key in ('id', 'state', 'lastUpdateDate', 'totalSnippets')}


def refresh():
    if not os.getenv('CONTEXT7_API_KEY'):
        raise SystemExit('Refreshing requires a Context7 API key with write access.')
    before = metadata()['lastUpdateDate']
    body = json.dumps({'libraryName': LIBRARY}).encode()
    request('https://context7.com/api/v1/refresh', body)
    print('Refresh requested for', LIBRARY, 'previous update', before, flush=True)
    for _ in range(30):
        time.sleep(60)
        index = metadata()
        print('Index', index, flush=True)
        if index['state'] in ('failed', 'error'):
            raise SystemExit('Context7 reported a failed refresh.')
        if index['state'] == 'finalized' and index['lastUpdateDate'] > before and index['totalSnippets'] > 0:
            return
    raise SystemExit('No newer finalized index yet. Check the library status before requesting another refresh.')


def questions():
    cases = json.loads(CASES.read_text())
    # An obsolete install command still contains the right module name.
    # Require the exact version currently recommended to a new host.
    guide = (ROOT / 'docs/installation.md').read_text()
    command, = re.findall(r'^go get github\.com/assurrussa/flint@\S+$', guide, re.M)
    install = next(case for case in cases if case['id'] == 'install')
    install['evidence'] = [command]
    return cases


def lookup(case, language, guide):
    query = case[language]
    hint = case.get('exampleLanguage', 'Go')
    if guide:
        query = case.get('lookup', query)
        hint = case.get('lookupLanguage', hint)
    args = {'libraryId': LIBRARY, 'query': query}
    if hint:
        args['language'] = hint
    return mcp('query-docs', **args)


def has_evidence(text, term):
    # Keep punctuation on open expressions such as .Menu( and Validate[.
    left = r'(?<!\w)' if term[0].isalnum() else ''
    right = r'(?!\w)' if term[-1].isalnum() else ''
    if term.startswith(('go get ', '@assurrussa/')) or term[0].isdigit():
        right = r'(?![\w+/@-]|\.\w)'
    elif term.startswith('flint:'):
        right = r'(?![\w-]|:\w)'
    return re.search(left + re.escape(term) + right, text) is not None


def grade(question, text):
    # The rules at the start of every reply mention several Flint symbols.
    # Only accept evidence in an excerpt attributed to the expected source.
    sources = []
    match = None
    chunks = re.split(r'^-{8,}[ \t]*\r?$', text, flags=re.M)
    for chunk in chunks:
        matches = list(SOURCE.finditer(chunk))
        if len(matches) != 1:
            continue
        source = matches[0]
        file = FLINT_FILE.match(source[1])
        if not file:
            continue
        path = urllib.parse.unquote(file[1])
        sources.append(path)
        if match or path not in question['from']:
            continue
        body = chunk[source.end():].partition('\n')[2]
        evidence = next((word for word in question['evidence'] if has_evidence(body, word)), None)
        if evidence:
            match = {'source': path, 'rank': len(sources), 'term': evidence}
    return {'sources': list(dict.fromkeys(sources)), 'sourceHit': bool(set(sources).intersection(question['from'])),
            'match': match}


def public_sample():
    # Public samples vary even for the same index. They cannot measure retrieval.
    url = f'https://context7.com{LIBRARY}/llms.txt'
    req = urllib.request.Request(url, headers={'Accept': 'text/plain'})
    with urllib.request.urlopen(req, timeout=60) as response:
        text = response.read().decode()
    rules = json.loads((ROOT / 'context7.json').read_text())['rules']
    header = text.partition('\n### ')[0].splitlines()
    if not rules or any('- ' + rule not in header for rule in rules):
        raise SystemExit('The public sample does not confirm the current library rules.')
    install = next(case for case in questions() if case['id'] == 'install')
    match = grade(install, text)['match']
    if not match:
        raise SystemExit('The public sample does not confirm the installation revision. Check the guide via MCP.')
    print('Public sample:', url)
    print(len(rules), 'rules and the installation command in', match['source'])
    print(match['term'])
    print('No refresh or MCP queries ran.')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument('--sample', action='store_true', help='Check the public sample without an API key')
    mode.add_argument('--refresh', action='store_true', help='Request and wait for a new public index')
    mode.add_argument('--report', type=Path, help='Output JSON, updated after each question')
    parser.add_argument('--resume', action='store_true', help='Continue the same edition of a saved report')
    suites = parser.add_mutually_exclusive_group()
    suites.add_argument('--smoke', dest='suite', action='store_const', const='smoke',
                        help='Limit the run to installation, roles, grid and form')
    suites.add_argument('--guide', dest='suite', action='store_const', const='guide',
                        help='Test the English searches copied from the guide')
    parser.add_argument('--minimum', type=int, default=95, choices=range(101), metavar='0..100')
    args = parser.parse_args()
    if not args.report and (args.resume or args.suite):
        parser.error('Use --resume, --smoke and --guide with --report.')
    if args.sample:
        return public_sample()
    if args.refresh:
        return refresh()
    cases = questions()
    suite = args.suite or 'full'
    languages = ('en',) if suite == 'guide' else ('en', 'ru')
    if suite == 'smoke':
        cases = [case for case in cases if case['id'] in ('install', 'roles', 'grid', 'form')]
    # Check local inputs before spending any of the library's query quota.
    results = []
    if args.resume:
        if not args.report.is_file():
            raise SystemExit('Saved report is missing. Start a new report.')
        old = json.loads(args.report.read_text())
        if old.get('scoringVersion') != SCORING_VERSION or old['questions'] != cases:
            raise SystemExit('Questions or scoring changed. Start a new report.')
        if old.get('suite') != suite:
            raise SystemExit('The saved suite is different. Start a new report.')
        results = old['results']
    elif args.report.exists():
        raise SystemExit('Choose a new report path or use --resume.')
    args.report.parent.mkdir(parents=True, exist_ok=True)
    done = {(row['id'], row['language']) for row in results}
    if len(done) != len(results) or not done <= {(case['id'], lang) for case in cases for lang in languages}:
        raise SystemExit('Invalid or duplicate entries in the saved report.')

    resolved = mcp('resolve-library-id', libraryName=TITLE, query=cases[0]['en'])
    ids = re.findall(r'Context7-compatible library ID:\s*(\S+)', resolved)
    if not ids or ids[0] != LIBRARY:
        raise SystemExit('Unexpected first search result. Expected ' + LIBRARY)
    edition = metadata()
    print('Resolved', LIBRARY, edition, flush=True)
    if edition['state'] != 'finalized':
        raise SystemExit('The index is not ready. Check again after processing.')
    if args.resume and old['edition'] != edition:
        raise SystemExit('Index changed. Start a new report.')
    for case in cases:
        for language in languages:
            key = (case['id'], language)
            if key in done:
                continue
            reply = lookup(case, language, suite == 'guide')
            result = dict(id=case['id'], language=language, **grade(case, reply))
            results.append(result)
            print(*key, result['match'] or result['sources'], flush=True)
            report = {'scoringVersion': SCORING_VERSION, 'suite': suite, 'edition': edition,
                      'checkedAt': datetime.now(timezone.utc).isoformat(),
                      'questions': cases, 'results': results}
            args.report.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
            time.sleep(1)
    if metadata() != edition:
        raise SystemExit('Index changed during the run. Repeat against a single revision.')
    for lang in (*languages, 'all'):
        rows = [r for r in results if lang == 'all' or r['language'] == lang]
        hits = sum(bool(r['match']) for r in rows)
        print(lang, len(rows), 'questions,', sum(r['sourceHit'] for r in rows), 'source hits,', hits, 'with evidence')
    if not any(row['match'] for row in results if row['id'] == 'install'):
        sys.exit('No installation answer contained the documented revision.')
    if len(results) != len(languages) * len(cases) or 100 * hits < args.minimum * len(results):
        sys.exit('Below the configured retrieval target.')


if __name__ == '__main__':
    main()
