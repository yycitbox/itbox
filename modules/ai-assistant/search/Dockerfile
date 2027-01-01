# The search engine behind the assistant's web search: it asks public search
# engines and gives back their results. Only the AI service can reach it.
FROM searxng/searxng:2026.12.29-66aa12c6f
COPY settings.yml /etc/searxng/settings.yml
COPY --chmod=755 start.sh /usr/local/searxng/itbox-start.sh
ENTRYPOINT ["/usr/local/searxng/itbox-start.sh"]
