# TypeSafe System One

[System One](https://docs.typesafe.ai/api/system-one.md) · [OpenAPI 0.2.0](https://api.typesafe.ai/openapi.json) · 用户提供的接口文档原文节选

## POST /v1/systemone

> Answer one or more questions about the content supplied in `state`.
>
> You can mix question types in one request. Answers use the same names as the
> questions, so you can match each result to its question. The response also includes
> the model used and token usage.

```yaml
servers:
  - url: https://api.typesafe.ai
```

> Send your API key in the Authorization header as `Bearer <API_KEY>`.

```yaml
      parameters:
        - name: TypeSafe-Danger-Zone-Images
          in: header
          description: Set to true to use assets or box questions.
          schema:
            type: string
            enum:
              - 'true'
          example: 'true'
        - name: TypeSafe-Danger-Zone-Long-Context
          in: header
          description: Set to true to use long context.
          schema:
            type: string
            enum:
              - 'true'
          example: 'true'
        - name: model
          in: query
          description: >-
            Name or alias of the model to use. Supply it here or in the request
            body. If supplied in both places, the values must match exactly.
          schema:
            type: string
```

## SystemOneRequest

```yaml
        state:
          anyOf:
            - type: string
            - additionalProperties: true
              type: object
            - items: {}
              type: array
          x-accepts: string | object | array
          title: State
          description: The content all questions in this request refer to.
```

```yaml
        questions:
          additionalProperties:
            $ref: '#/components/schemas/Question'
          type: object
          minProperties: 1
          title: Questions
          description: >-
            Questions to ask about the content, each with a name you choose. The
            response uses those names to identify the answers.
```

```yaml
        assets:
          additionalProperties:
            $ref: '#/components/schemas/Asset'
          type: object
          minProperties: 1
          title: Assets
          description: >-
            Media assets keyed by an opaque placeholder (recommend a per-image
            UUID). Each placeholder, wherever it appears as or inside a string
            in state, question instructions, or criteria, is replaced with the
            asset. Image assets require a vision-language model.
      type: object
      required:
        - state
        - questions
```

## Asset

```yaml
        format:
          type: string
          enum:
            - png
            - jpg
            - jpeg
          title: Format
          description: >-
            The image format, required with data_base64. The actual format is
            detected from the bytes.
        data_base64:
          type: string
          title: Data Base64
          description: Base64-encoded image data.
        part:
          type: string
          title: Part
          description: >-
            In a multipart request, the name of the image part this asset uses.
            With part, data_base64 is ignored.
```

## multipart/form-data

```yaml
          multipart/form-data:
            schema:
              type: object
              description: >-
                The JSON request as the first part, named request, then each
                image as its own part. Every image part needs a unique,
                non-empty name and must be used by exactly one asset's part.
```

## Question

```yaml
      discriminator:
        propertyName: type
        mapping:
          noul: '#/components/schemas/NoulQuestion'
          choice: '#/components/schemas/ChoiceQuestion'
          score: '#/components/schemas/ScoreQuestion'
          box: '#/components/schemas/BoxQuestion'
```

### NoulQuestion

```yaml
        instructions:
          anyOf:
            - type: string
            - additionalProperties: true
              type: object
            - items: {}
              type: array
            - type: 'null'
          x-accepts: string | object | array
          title: Instructions
          description: The yes/no question or statement to evaluate.
```

```yaml
        criteria:
          anyOf:
            - $ref: '#/components/schemas/NoulCriteria'
            - type: 'null'
          description: Criteria clarifying what counts as a yes or no answer.
          examples:
            - 'false': A legitimate conversation
              'true': Unsolicited advertising
```

### ChoiceQuestion

```yaml
          type: object
          minProperties: 1
          maxProperties: 255
          title: Criteria
          description: >-
            Choice names and descriptions of when each applies. A choice without
            a description is interpreted by its name alone.
```

### ScoreQuestion

```yaml
          type: array
          minItems: 1
          maxItems: 10
          title: Criteria
          description: >-
            Ordered descriptions of the score levels. Each description's
            position determines its score, starting at zero.
```

## SystemOneResponse

```yaml
        answers:
          additionalProperties:
            $ref: '#/components/schemas/Answer'
          type: object
          minProperties: 1
          title: Answers
          description: >-
            Answers keyed by the question names supplied in the request. Each
            answer's type matches its question's type.
```

```yaml
      required:
        - model
        - answers
        - usage
```

### NoulAnswer

> Probability of a yes answer or a true statement, from 0 to 1. Values
> near 1 favor yes or true, values near 0 favor no or false, and
> values near 0.5 indicate uncertainty.

### ChoiceAnswer

```yaml
      required:
        - type
        - choice
        - confidence
        - probabilities
```

### ScoreAnswer

> Expected score: the probability-weighted average of the rubric
> levels. May fall between integer levels.

### BoxAnswer

> The box's edges as fractions of image height and width, from 0 to 1.
> Each coordinate is the expected value of its edge's predicted
> position.

> Confidence for the given box, from 0 to 1, with 1 being more
> confident. Null when the model does not provide confidence.

## HTTPBadRequestError

> Application validation failures returned with HTTP status 400.

```yaml
        detail:
          title: Detail
          anyOf:
            - type: string
            - additionalProperties: true
              type: object
```

## HTTPValidationError

> Request validation failures returned with HTTP status 422.

```yaml
        detail:
          items:
            $ref: '#/components/schemas/ValidationError'
          type: array
          title: Detail
```

```yaml
      required:
        - loc
        - msg
        - type
```
