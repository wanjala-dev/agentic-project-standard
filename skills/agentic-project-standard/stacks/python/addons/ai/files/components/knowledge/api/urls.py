from django.urls import path

from components.knowledge.api.views import AskView, DocumentsView, SearchView

urlpatterns = [
    path("documents/", DocumentsView.as_view(), name="knowledge-documents"),
    path("search/", SearchView.as_view(), name="knowledge-search"),
    path("ask/", AskView.as_view(), name="knowledge-ask"),
]
