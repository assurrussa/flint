"""Exercise Context7's official MCP tools against the public Flint library."""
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
SOURCE = re.compile(r'^Source:\s*https://github\.com/assurrussa/flint/blob/[^/]+/([^\s?#]+)', re.M)
CASES = ROOT / 'testdata/docs/context7.json'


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
        path = urllib.parse.unquote(source[1])
        sources.append(path)
        if match or path not in question['from']:
            continue
        body = chunk[source.end():].partition('\n')[2]
        evidence = next((word for word in question['evidence'] if word in body), None)
        if evidence:
            match = {'source': path, 'rank': len(sources), 'term': evidence}
    return {'sources': list(dict.fromkeys(sources)), 'sourceHit': bool(set(sources).intersection(question['from'])),
            'match': match}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument('--refresh', action='store_true', help='Request and wait for a new public index')
    mode.add_argument('--report', type=Path, help='Output JSON, updated after each question')
    parser.add_argument('--resume', action='store_true', help='Continue the same edition of a saved report')
    parser.add_argument('--smoke', action='store_true', help='Limit the run to installation, roles, grid and form')
    parser.add_argument('--minimum', type=int, default=95, choices=range(101), metavar='0..100')
    args = parser.parse_args()
    if args.refresh:
        if args.resume or args.smoke:
            parser.error('Use --resume and --smoke with --report.')
        return refresh()
    cases = questions()
    if args.smoke:
        cases = [case for case in cases if case['id'] in ('install', 'roles', 'grid', 'form')]
    resolved = mcp('resolve-library-id', libraryName=TITLE, query=cases[0]['en'])
    ids = re.findall(r'Context7-compatible library ID:\s*(\S+)', resolved)
    if not ids or ids[0] != LIBRARY:
        raise SystemExit('Unexpected first search result. Expected ' + LIBRARY)
    edition = metadata()
    print('Resolved', LIBRARY, edition, flush=True)
    if edition['state'] != 'finalized':
        raise SystemExit('The index is not ready. Check again after processing.')
    results = []
    if args.resume:
        old = json.loads(args.report.read_text())
        if old['edition'] != edition or old['questions'] != cases:
            raise SystemExit('Index or questions changed. Start a new report.')
        results = old['results']
    elif args.report.exists():
        raise SystemExit('Choose a new report path or use --resume.')
    args.report.parent.mkdir(parents=True, exist_ok=True)
    done = {(row['id'], row['language']) for row in results}
    if len(done) != len(results) or not done <= {(case['id'], lang) for case in cases for lang in ('en', 'ru')}:
        raise SystemExit('Invalid or duplicate entries in the saved report.')
    for case in cases:
        for language in ('en', 'ru'):
            key = (case['id'], language)
            if key in done:
                continue
            reply = mcp('query-docs', libraryId=LIBRARY, query=case[language])
            result = dict(id=case['id'], language=language, **grade(case, reply))
            results.append(result)
            print(*key, result['match'] or result['sources'], flush=True)
            report = {'edition': edition, 'checkedAt': datetime.now(timezone.utc).isoformat(),
                      'questions': cases, 'results': results}
            args.report.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
            time.sleep(1)
    if metadata() != edition:
        raise SystemExit('Index changed during the run. Repeat against a single revision.')
    for lang in ('en', 'ru', 'all'):
        rows = [r for r in results if lang == 'all' or r['language'] == lang]
        hits = sum(bool(r['match']) for r in rows)
        print(lang, len(rows), 'questions,', sum(r['sourceHit'] for r in rows), 'source hits,', hits, 'with evidence')
    if not any(row['match'] for row in results if row['id'] == 'install'):
        sys.exit('No installation answer contained the documented revision.')
    if len(results) != 2 * len(cases) or 100 * hits < args.minimum * len(results):
        sys.exit('Below the configured retrieval target.')


if __name__ == '__main__':
    main()
