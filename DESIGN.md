# DESIGN.md — plugin-http: the word `http`

The umbrella `DESIGN.md` holds the laws and the rules general to every word. This file holds the design of
the word `http`, which this repository serves. Its rules have ids of their own, `D-HTTP-<n>`, and cite the
umbrella's or another plugin's rules where they answer.

**D-HTTP-1 An `http` check sends one HTTP request from where the check runs and compares the status, the
headers and the body of the answer.** It names either a `url` or an `endpoint` its stack provides; with an
endpoint the scheme is the endpoint's `protocol` (http), and the host, port and path come from its address
(resolved where the check runs); for a check on the host the port is the published one, which for a check
instance is the one its `auto` publication leased. A check reaches an endpoint by its name, never by a host
port (D-ENDPOINT-4).

**D-HTTP-2 The request is sent as a program there would send it:** where names resolve, and an `https`
server is trusted when that place trusts it; the check reads the trusted authorities there with a shell and
`cat`, and needs no HTTP program. A `url` is reached, and a `ca_file` read, from where the check runs; an
endpoint is reached where it is resolved and reached through the venue's `forward` access. The request names its method (`get` by default, or `post`, `put`,
`delete`, `head`), and what the answer must be: `status`, `header`, `body`, `request_body`,
`follow_redirect` (a redirect is followed unless `false`), `ca_file`, `allow_insecure`.
