# The search engine behind the assistant's web search: it asks public search
# engines and gives back their results. Only the AI service can reach it.
FROM searxng/searxng:2026.12.29-66aa12c6f
# Not in /etc/searxng: that is a volume, and an update would keep the old file.
COPY settings.yml /usr/local/searxng/itbox-settings.yml
COPY --chmod=755 start.sh /usr/local/searxng/itbox-start.sh
ENTRYPOINT ["/usr/local/searxng/itbox-start.sh"]
