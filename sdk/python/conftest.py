"""Pytest configuration for the SDK test suite.

The pyapi default is fail-closed: it requires an API token and role policies
before serving traffic. The tests therefore supply a test token via the
environment before the bridge/pyapi global state is initialized. Production
deployments must configure their own token; this file is test-only.
"""

import os

os.environ.setdefault("MOHAWK_API_AUTH_MODE", "required")
os.environ.setdefault("MOHAWK_API_TOKEN", "test-token")
os.environ.setdefault("MOHAWK_UTILITY_ENFORCE_ROLES", "true")
