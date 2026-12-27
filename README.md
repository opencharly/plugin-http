# plugin-http

The `http` check verb: sends one HTTP request from where the check runs, and compares the answer.

## What it provides

- `verb:http` — takes exactly one of a `url`, or the name of an `endpoint` that the check's stack provides. An
  endpoint gives the whole address, so nobody writes it twice; its `protocol` must be `http`. The check passes when the server answers
  and everything the check names holds.

| Field | What it says |
|---|---|
| `status` | the status of the answer; without it every status will do |
| `header` | for each header, what its value must be; one sent twice is compared as `a, b` |
| `body` | what the body must be |
| `request_method` | `get`, the default, or `post`, `put`, `delete`, `head` |
| `request_body` | the text that is sent |
| `follow_redirect` | with `false`, a redirect is itself the answer |
| `ca_file` | a file, where the check runs, with the certificate authorities to trust |
| `allow_insecure` | with `true`, every certificate will do |

The request is sent as a program there would send it: the names that place knows are resolved, and an `https`
server is trusted when that place trusts it. No HTTP program is needed there; for `https` the check reads the
trusted authorities with a shell and `cat`.

A server that does not answer fails the check, so a `retry` waits for it.

## Use it

The verb is built into charly, so a check in a candy or a deployment names only the request:

```yaml
- check: the page greets the reader
  http: {endpoint: page, body: {contains: hello}}
  retry: {until: 30s}

- check: the service reports that it is healthy
  http: {url: "http://127.0.0.1:8080/health", status: 200, body: {json: {path: state, match: {equals: ok}}}}

- check: plain http leads to https
  http: {url: "http://127.0.0.1/", follow_redirect: false, status: 301, header: {Location: {matches: "^https:"}}}
```

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-http/plugin-http/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
