"""HTTP adapter: parse the request into a command, call the use case, map the result. Authenticated,
like every endpoint (DRF's default permission)."""

import uuid
from typing import Any

from drf_spectacular.utils import extend_schema
from rest_framework import serializers, status
from rest_framework.request import Request
from rest_framework.response import Response
from rest_framework.views import APIView

from components.knowledge.application import service
from components.knowledge.application.commands import AddDocument, Ask
from components.knowledge.application.queries import Search


class DocumentIn(serializers.Serializer[Any]):
    title = serializers.CharField(max_length=300)
    text = serializers.CharField(max_length=200_000)


class DocumentOut(serializers.Serializer[Any]):
    id = serializers.IntegerField()
    passages = serializers.IntegerField()


class HitOut(serializers.Serializer[Any]):
    document_id = serializers.IntegerField()
    title = serializers.CharField()
    text = serializers.CharField()
    score = serializers.FloatField()


class SearchIn(serializers.Serializer[Any]):
    q = serializers.CharField(max_length=500)
    limit = serializers.IntegerField(min_value=1, max_value=20, default=5)


class AskIn(serializers.Serializer[Any]):
    question = serializers.CharField(max_length=2000)
    thread_id = serializers.CharField(max_length=100, required=False)


class AnswerOut(serializers.Serializer[Any]):
    answer = serializers.CharField()
    sources = HitOut(many=True)
    thread_id = serializers.CharField()


class DocumentsView(APIView):
    @extend_schema(request=DocumentIn, responses={201: DocumentOut})
    def post(self, request: Request) -> Response:
        data = DocumentIn(data=request.data)
        data.is_valid(raise_exception=True)
        try:
            added = service.add_document(AddDocument(**data.validated_data))
        except service.EmptyDocumentError as e:
            raise serializers.ValidationError({"text": str(e)}) from e
        return Response(DocumentOut(added).data, status=status.HTTP_201_CREATED)


class SearchView(APIView):
    @extend_schema(parameters=[SearchIn], responses={200: HitOut(many=True)})
    def get(self, request: Request) -> Response:
        params = SearchIn(data=request.query_params)
        params.is_valid(raise_exception=True)
        hits = service.search(Search(text=params.validated_data["q"], limit=params.validated_data["limit"]))
        return Response(HitOut(hits, many=True).data)


class AskView(APIView):
    @extend_schema(request=AskIn, responses={200: AnswerOut})
    def post(self, request: Request) -> Response:
        data = AskIn(data=request.data)
        data.is_valid(raise_exception=True)
        thread_id = data.validated_data.get("thread_id") or str(uuid.uuid4())
        # Threads are per user: the saved state is keyed by user and thread, so one user's thread id
        # never reaches another user's conversation.
        owned = f"user-{request.user.pk}:{thread_id}"
        answer = service.ask(Ask(question=data.validated_data["question"], thread_id=owned))
        out = AnswerOut(answer).data
        out["thread_id"] = thread_id
        return Response(out)
