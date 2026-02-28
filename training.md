# PoC: separation of business logic and auth flows

## Problem statement

Usually, the authentication, authorization, and all related steps are implemented in every single
service requiring user info, i.e. all of them.

To minimise the coupling of the auth/auth flow with business logic, removing the dependency of
the business logic services on particular auth/auth provider, and reducing the re-implementation
of the common logic required for JWT validation and parsing in every single one, let’s look at the
different approach for it.

## Definitions

**User management** is “system for handling user accounts, including creating them, controlling
their privileges, and deleting them when they’re no longer needed”.

**Authentication** is “the process or action of verifying the identity of a user or process”.

**Authorisation** is “the process of giving someone the ability to access a resource”.

**Business logic** is “the part of the program that encodes the real-world business rules that
determine how data can be created, stored, and changed”.

## Recommendation

The idea is to separate all 4 components from definition into its own small independent systems:

- `Keycloak` or any other user management system
- `Keycloak` or any other `OAuth2` compatible services for authentication
- `Oauthkeeper`, `envoy`, `ambassador`, or any other similar projects for authentication
  verification and authorisation flows.
- Keep the original services for business logic as they are but remove JWT parsing and
  authorization checks.

## Real world example

There are few systems which are directly using the similar approach. The most known one is
[Istio](https://istio.io), a platform for service mesh. It provides not only access proxy for each
pod but also extensive observability wiring through it.

Eventually, when we get to the point we need to build zero-trust environment, we can switch to Istio.

## Proof of concept

In the PoC we introduced the following components to be representative of:

- `Keycloak` for User Management and Authentication. It represents itself in the real system.
- `Web Service` for `OAuth2` authentication on behalf of the user and for setting the resource (token)
  in user’s cookie. It represents the API Gateway or backend for frontend endpoint in the real system.
- `Oauthkeeper` for authentication validation and authorisation. It represents itself in the real system.
- `Worker` for business logic service. In PoC we have a single worker image, but deployed 3 times in
  different configurations, hence, we have 3 different kubernetes services representing eventually
  the same worker deployment.

The PoC demonstrates the way business logic, worker, works in the system with authentication and
authorisation present but not directly involving in it. Instead, worker, relies on 4 custom headers
injected into the request by proxy in case it’s been approved and validated:
`X-User-Name`, `X-User-Email`, `X-User-Subject`, `X-User-Scope`. As a result, the business logic
service stays clear of any dependencies on auth/auth or user management systems, and has no
knowledge of JWT or authorisation policies. However, for its operations it still gets the relevant
information about the authorised users: username, email, and whatnot - and can act accordingly.

Here is a high-level picture of the components and request flows in the PoC:
![PoC: How does it work](doc/fullflow.png)

### Step 1: Authenticate

When you first open the page https://auth-demo.test, you can see the following screen explaining
the structure and mapping what request will do what:

![Landing page](doc/landing.png)

Before we can proceed, we, as a user, need to acquire resource proving our identity, i.e. to get
something for verification down the road. For that, we need to progress through authentication flow.
For that click the keycloak link at the top of the page, redirecting you to the first step of the flow:
https://login.auth-demo.test which is a login page of keycloak:

![Login screen](doc/login.png)

User has already been created and configured for the PoC, the credential are listed on the page
and in the screenshot: `demo-user` and `test`. Once you click sign-in, the second step of the authentication
will be kicked off, i.e. you will be redirected with the challenge attribute to https://auth-demo/callback,
which is a part of the standard `OAuth2` flow. In our PoC, the web service component is responsible
for handling it, and will proceed with further steps directly communicating with keycloak on your,
`demo-user`, behalf to get authentication resource, i.e. `JWT` (token). The received token will be
returned and set as a cookie in your browser. The full flow you can see here:
[web/cmd/service.go#L49](web/cmd/service.go#L49)

### Step 2: Access service with cookie

If you click check button next to `/request`, you can see in the diagram that we will send the
request to web service directly and pass the previously established cookie with it. The cookie
contains the `JWT`. In response, you receive the content of the token as a proof of the accepted
and verified request. The implementation of the full validation is out of scope for this PoC and hence,
the signature validation hasn’t been implemented.
(note: the main purpose of this PoC is to get rid of this steps: parsing and validating `JWT` token
from business logic): [web/cmd/service.go#L110](web/cmd/service.go#L110)

![Web cookie](doc/step2.png)

### Step 3: Access worker directly with no authorization

We can see, what happens if we access the worker service directly with no intermediate components
involved. We technically still pass the cookie, but the worker knows nothing about keycloak or any
auth/auth service we have in our system. All it knows is its business logic and expects some input
about user via headers.

Click the check button next to `/api/status` request, to see the response from the worker.
As expected, we get empty response:

![No auth request](doc/step3.png)

Note: all the workers are built upon the same docker image, and the behaviour of all of them is
the same. The only difference is the input configuration:
[worker/cmd/service.go#L69](worker/cmd/service.go#L69)

### Step 4: Access worker via global proxy

Next, let’s introduce a global reverse proxy into the system, which will be intercepting requests,
match them to upstream services, verify authentication resource and authorise the requests.

For that click on check button next to `/internal/api/status` request:

![Global proxy auth](doc/step4.png)

First, the request goes to proxy, we use `oauthkeeper` for that, which matches the request and
extracts the authentication and authorisation information from cookie of the request:
[k8s/proxy.yaml#L103](k8s/proxy.yaml#L103)
If all good, it fills the headers and passes the request further to the mapped upstream service,
worker in our case.

As per usual, worker does nothing but response with the page showing what headers it received.

Note: since the worker for this flow deployed as a regular kubernetes service/pod it is still
accessible internally inside cluster without any authentication tokens directly, i.e. not through
the reverse proxy. Which can be required or not feature. This is a con of having global auth proxy. 

### Step 5: Access worker behind sidecar

This step is pretty much similar to the step 4, but in this case we have a few changes:

- The worker service is not directly accessible even for service to service requests inside the
  cluster. All requests are proxied via sidecar service, we use oathkeeper for that.
- The auth info is expected to be store inside Auhtorization header, not inside the cookie

For that, click check button next to `/sidecar/api/status` The JavaScript will convert the cookie
token into Authorization header and send request to service responsible for this request types.
In our case, it’s a single pod with two containers, first one is accessible and is a proxy
([k8s/worker-service-sidecar.yaml#L41](k8s/worker-service-sidecar.yaml#L41)), which then redirects
based on the rules ([k8s/worker-service-sidecar.yaml#L115](k8s/worker-service-sidecar.yaml#L115))
all request to the second container, which is a regular worker, which we’ve seen multiple times
before. As a result, we see the same header received by worker as per usual:

![Sidecar auth](doc/step5.png)

### Step 6: Service to service communication

The sidecar configuration especially shines for transparent work with direct-from-user via
service-to-service requests. For that we have the last flow configured, click check button next to
`/request/worker` request:

![Service to service auth](doc/step6.png)

In this flow, first, we send request to web service, as usual using cookie to authenticate the user.
Web service extracts the token from the cookie and pack it in to the Authorization header for the 
follow up request to the worker, i.e. service-to-service request on behalf of the user. The worker
is used here, is the one configured with sidecar, the same we saw in step 5. After receiving response
from the worker the web service sends it back to the user:
[web/cmd/service.go#L119](web/cmd/service.go#L119)

In this example, web service could not access worker directly bypassing the user information,
since the worker configured with a sidecar doing authorisation. Similar concepts and configuration
are commonly used for zero trust networks, and this configuration is used in Istio by default for
instance.

