package server

// openAPISpec documents the service for n8n's HTTP Request node and for agents.
// It is embedded rather than generated so the contract is reviewable in a diff.
var openAPISpec = []byte(`{
  "openapi": "3.1.0",
  "info": {
    "title": "Content service (smc-serve)",
    "version": "0.1.0",
    "description": "Local HTTP surface over the social-media-cli. Auth is a single shared password sent as a bearer token."
  },
  "servers": [{ "url": "http://127.0.0.1:8787" }],
  "security": [{ "passwordAuth": [] }],
  "components": {
    "securitySchemes": {
      "passwordAuth": { "type": "http", "scheme": "bearer" }
    },
    "schemas": {
      "Error": {
        "type": "object",
        "properties": {
          "ok": { "type": "boolean", "const": false },
          "data": { "type": "null" },
          "error": {
            "type": "object",
            "properties": {
              "code": { "type": "string" },
              "message": { "type": "string" },
              "hint": { "type": "string" },
              "details": { "type": "object" }
            },
            "required": ["code", "message"]
          }
        }
      },
      "Draft": {
        "type": "object",
        "properties": {
          "id": { "type": "string" },
          "title": { "type": "string" },
          "body": { "type": "string" },
          "media": { "type": "array", "items": { "type": "string" } },
          "platforms": { "type": "array", "items": { "type": "string" } },
          "status": { "type": "string", "enum": ["draft", "approved", "scheduled", "published", "failed"] },
          "zernio_post_id": { "type": "string" },
          "scheduled_for": { "type": "string" },
          "created_at": { "type": "string", "format": "date-time" },
          "updated_at": { "type": "string", "format": "date-time" }
        }
      }
    }
  },
  "paths": {
    "/health": {
      "get": {
        "security": [],
        "summary": "Liveness and build identity",
        "responses": { "200": { "description": "OK" } }
      }
    },
    "/v1/auth/check": {
      "post": {
        "summary": "Verify the password",
        "responses": { "200": { "description": "Authenticated" }, "401": { "description": "Bad password", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Error" } } } } }
      }
    },
    "/v1/workspaces": {
      "get": {
        "summary": "Identity of the workspace behind a profile's key",
        "parameters": [{ "name": "profile", "in": "query", "schema": { "type": "string" } }],
        "responses": { "200": { "description": "Raw Zernio /auth/verify response" } }
      }
    },
    "/v1/accounts": {
      "get": {
        "summary": "Connected channels",
        "parameters": [
          { "name": "profile", "in": "query", "schema": { "type": "string" } },
          { "name": "limit", "in": "query", "schema": { "type": "integer", "maximum": 100 } },
          { "name": "cursor", "in": "query", "schema": { "type": "string" } }
        ],
        "responses": { "200": { "description": "Raw Zernio /accounts response" } }
      }
    },
    "/v1/posts": {
      "get": {
        "summary": "List posts",
        "parameters": [
          { "name": "profile", "in": "query", "schema": { "type": "string" } },
          { "name": "status", "in": "query", "schema": { "type": "string" } },
          { "name": "limit", "in": "query", "schema": { "type": "integer", "maximum": 100 } },
          { "name": "cursor", "in": "query", "schema": { "type": "string" } }
        ],
        "responses": { "200": { "description": "Raw Zernio /posts response" } }
      },
      "post": {
        "summary": "Create or schedule a post",
        "parameters": [
          { "name": "profile", "in": "query", "schema": { "type": "string" } },
          { "name": "Idempotency-Key", "in": "header", "schema": { "type": "string" } }
        ],
        "requestBody": { "required": true, "content": { "application/json": { "schema": { "type": "object" } } } },
        "responses": { "200": { "description": "Raw Zernio post response" }, "202": { "description": "Publish job accepted" } }
      }
    },
    "/v1/posts/{id}": {
      "get": { "summary": "Get one post", "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }], "responses": { "200": { "description": "Post" } } },
      "delete": { "summary": "Delete a post", "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }], "responses": { "200": { "description": "Deleted" } } }
    },
    "/v1/posts/{id}/retries": {
      "post": { "summary": "Retry failed destinations", "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }], "responses": { "202": { "description": "Job accepted" } } }
    },
    "/v1/drafts": {
      "get": {
        "summary": "List local drafts",
        "parameters": [{ "name": "status", "in": "query", "schema": { "type": "string" } }],
        "responses": { "200": { "description": "Draft array", "content": { "application/json": { "schema": { "type": "array", "items": { "$ref": "#/components/schemas/Draft" } } } } } }
      },
      "post": {
        "summary": "Create a local draft",
        "requestBody": { "required": true, "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Draft" } } } },
        "responses": { "201": { "description": "Created", "content": { "application/json": { "schema": { "$ref": "#/components/schemas/Draft" } } } } }
      }
    },
    "/v1/drafts/{id}": {
      "get": { "summary": "Get a draft", "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }], "responses": { "200": { "description": "Draft" } } },
      "patch": { "summary": "Update a draft", "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }], "requestBody": { "required": true, "content": { "application/json": { "schema": { "type": "object" } } } }, "responses": { "200": { "description": "Updated" } } },
      "delete": { "summary": "Delete a draft", "parameters": [{ "name": "id", "in": "path", "required": true, "schema": { "type": "string" } }], "responses": { "200": { "description": "Deleted" } } }
    }
  }
}
`)
