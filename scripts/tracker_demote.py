#!/usr/bin/env python3
"""Preview or test one primary-to-secondary move on a disposable Tracker issue."""
import argparse
import hashlib
import http.client
import json
import os
import re
import sys
from urllib.parse import urlsplit


class ProbeError(Exception):
    pass


def number(value):
    if not re.fullmatch(r"[1-9][0-9]*", str(value)):
        raise ProbeError("invalid project number or version")
    return int(value)


def project_id(ref):
    return number(ref.get("shortId", ref.get("id")))


def read_issue(request, key):
    card = request("/issues/" + key + "?fields=project,summary")
    if card["key"] != key:
        raise ProbeError("issue key changed")
    roles = card["project"]
    if not isinstance(roles, dict) or set(roles) != {"primary", "secondary"} or not isinstance(roles["secondary"], list):
        raise ProbeError("incomplete project roles")
    primary = project_id(roles["primary"]) if roles["primary"] is not None else None
    secondary = sorted(project_id(ref) for ref in roles["secondary"])
    if primary in secondary or len(set(secondary)) != len(secondary):
        raise ProbeError("duplicate membership")
    return number(card["version"]), primary, secondary


def check_links(request, key):
    links = request("/issues/" + key + "/links")
    if not isinstance(links, list):
        raise ProbeError("missing links")
    for link in links:
        kind, other = link["type"]["id"], link["object"]["key"]
        if not all(isinstance(v, str) and v.strip() for v in (kind, other)):
            raise ProbeError("invalid link type or issue key")
        if link["direction"] not in ("inward", "outward"):
            raise ProbeError("incomplete link")
        if kind.strip() == "subtask" and link["direction"] == "outward":
            raise ProbeError("issue has children")


def probe(args):
    if not re.fullmatch(r"[A-Z][A-Z0-9_]*", args.queue) or not re.fullmatch(args.queue + r"-[1-9][0-9]*", args.key):
        raise ProbeError("expected a single ticket in the specified test queue")
    project = number(args.project)
    base = os.environ.get("TRACKER_API_URL", "").rstrip("/")
    url = urlsplit(base)
    if not url.hostname or url.username is not None or url.query or url.fragment or not url.path.endswith("/v3"):
        raise ProbeError("set TRACKER_API_URL to the trusted test API root ending in /v3")
    connection = http.client.HTTPSConnection
    if url.scheme == "http" and url.hostname in ("127.0.0.1", "::1"):
        connection = http.client.HTTPConnection
    elif url.scheme != "https":
        raise ProbeError("HTTPS required")
    token = os.environ.get("TRACKER_TOKEN")
    org = os.environ.get("TRACKER_ORG_ID")
    cloud = os.environ.get("TRACKER_CLOUD", "false").lower()
    if not token or not org or cloud not in ("true", "false"):
        raise ProbeError("check TRACKER_TOKEN, TRACKER_ORG_ID and optional TRACKER_CLOUD")
    org_header = "X-Cloud-Org-ID" if cloud == "true" else "X-Org-ID"
    headers = {"Authorization": "OAuth " + token, org_header: org, "Content-Type": "application/json"}

    def request(path, body=None):
        conn = connection(url.hostname, url.port, timeout=20)
        try:
            conn.request("GET" if body is None else "PATCH", url.path + path, body, headers)
            response = conn.getresponse()
            if not 200 <= response.status < 300 or response.status == 206:
                raise ProbeError(f"HTTP {response.status}")
            if body is None:
                data = json.load(response)
                if isinstance(data, list) and (int(response.getheader("X-Total-Pages", "1")) > 1 or
                                               int(response.getheader("X-Total-Count", len(data))) != len(data)):
                    raise ProbeError("partial links")
                return data
        finally:
            conn.close()

    version, primary, secondary = read_issue(request, args.key)
    if primary is None and project in secondary:
        print("already secondary, no write")
        return
    if primary != project or len(secondary) >= 39:
        raise ProbeError("wrong primary or secondary limit reached")
    check_links(request, args.key)
    target = sorted(secondary + [primary])
    path = f"/issues/{args.key}?version={version}"
    body = json.dumps({"project": {"primary": None, "secondary": target}})
    fingerprint = json.dumps([base, org_header, org, path, primary, secondary, body])
    digest = hashlib.sha256(fingerprint.encode()).hexdigest()
    if args.apply is None:
        print(f"Preview PATCH {base}{path}")
        print(body)
        print("To change this test ticket, repeat with --apply", digest)
        return
    if args.apply != digest:
        raise ProbeError("preview changed, no write")
    print("Sending one PATCH. If unconfirmed, inspect the issue before retrying.", flush=True)
    request(path, body)
    after, current, other = read_issue(request, args.key)
    if current is not None or other != target or after <= version:
        raise ProbeError("unconfirmed membership or version")
    print("verified primary=null secondary=" + json.dumps(other))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("--queue", required=True, help="disposable test queue key")
    parser.add_argument("key")
    parser.add_argument("project", help="expected primary project number")
    parser.add_argument("--apply", metavar="DIGEST", help="send the previewed PATCH once")
    try:
        probe(parser.parse_args())
    except ProbeError as error:
        sys.exit(str(error))
    except (OSError, http.client.HTTPException, ValueError, TypeError, KeyError, AttributeError):
        sys.exit("connection failed or incomplete Tracker response")
