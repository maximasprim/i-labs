import httpx

from app.config import load


def settings(**env):
    base = {"AI_ENV": "development"}
    base.update(env)
    return load(base)


class Recorder:
    """An httpx transport that records requests and answers from a script."""

    def __init__(self, *responses):
        self.requests: list[httpx.Request] = []
        self.responses = list(responses)

    def __call__(self, request: httpx.Request) -> httpx.Response:
        self.requests.append(request)
        r = self.responses.pop(0) if len(self.responses) > 1 else self.responses[0]
        if callable(r) and not isinstance(r, Exception):
            r = r(request)  # a function can decide the answer per request
        if isinstance(r, Exception):
            raise r
        return r

    def client(self) -> httpx.Client:
        return httpx.Client(transport=httpx.MockTransport(self))

    @property
    def last(self) -> httpx.Request:
        return self.requests[-1]


def ok(body: dict, status: int = 200) -> httpx.Response:
    return httpx.Response(status, json=body)
